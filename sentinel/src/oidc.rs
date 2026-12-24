use std::io::{Read, Write};
use std::net::TcpListener;
use std::sync::mpsc::{self, Receiver, Sender};
use std::thread;
use std::time::Duration;

use anyhow::{Context, anyhow};
use openidconnect::core::{
    CoreAuthenticationFlow, CoreClient, CoreIdToken, CoreProviderMetadata, CoreTokenResponse,
};
use openidconnect::reqwest::http_client;
use openidconnect::{
    AuthorizationCode, ClientId, CsrfToken, DiscoveryError, IssuerUrl, Nonce, OAuth2TokenResponse,
    PkceCodeChallenge, RedirectUrl, RequestTokenError, Scope,
};
use serde::Deserialize;
use thiserror::Error;
use tracing::{error, warn};
use url::Url;

use crate::config::config;

const DEFAULT_TIMEOUT: Duration = Duration::from_secs(300);

/// Per-connection read/write timeout for the local callback server, so an idle
/// connection (e.g. a browser speculative preconnect) cannot block the real callback.
const CALLBACK_IO_TIMEOUT: Duration = Duration::from_secs(5);

const TRUSTED_AUDIENCE: &str = "server";

#[derive(Debug, Error)]
pub enum OidcError {
    #[error("timed out waiting for OIDC login")]
    Timeout,
    #[error("invalid OIDC callback: state mismatch")]
    StateMismatch,
    #[error("identity provider unreachable")]
    Unavailable(#[source] anyhow::Error),
    #[error("OIDC misconfigured")]
    Config(#[source] anyhow::Error),
    #[error("OIDC login denied or not completed")]
    Denied(#[source] anyhow::Error),
    #[error("OIDC internal error")]
    Internal(#[source] anyhow::Error),
}

#[derive(Debug)]
pub struct OidcTokens {
    pub access_token: String,
    pub id_token: String,
    pub refresh_token: Option<String>,
}

#[derive(Debug, Deserialize)]
struct CallbackQuery {
    state: String,
    code: Option<String>,
    error: Option<String>,
    error_description: Option<String>,
}

pub fn authenticate(timeout: Option<Duration>) -> Result<OidcTokens, OidcError> {
    authenticate_on_thread(timeout).inspect_err(|err| {
        error!(
            error = err as &dyn std::error::Error,
            "OIDC authentication failed"
        )
    })
}

fn authenticate_on_thread(timeout: Option<Duration>) -> Result<OidcTokens, OidcError> {
    if tokio::runtime::Handle::try_current().is_ok() {
        let (tx, rx) = mpsc::channel();
        thread::spawn(move || {
            let result = authenticate_inner(timeout);
            let _ = tx.send(result);
        });
        return rx
            .recv()
            .context("auth thread closed")
            .map_err(OidcError::Internal)?;
    }

    authenticate_inner(timeout)
}

fn authenticate_inner(timeout: Option<Duration>) -> Result<OidcTokens, OidcError> {
    // Only covers the wait for the browser callback. Discovery and token exchange are
    // bounded by the HTTP client's own request timeout (reqwest blocking default: 30s).
    let timeout = timeout.unwrap_or(DEFAULT_TIMEOUT);

    let (port, listener) = bind_free_port()
        .context("failed to bind OIDC callback listener")
        .map_err(OidcError::Internal)?;
    let redirect_url = format!("http://127.0.0.1:{port}/callback");

    let issuer = format!("{}/realms/{}", config().oidc_url, config().oidc_realm);
    let issuer_url = IssuerUrl::new(issuer)
        .context("invalid OIDC issuer URL")
        .map_err(OidcError::Config)?;
    let provider_metadata =
        CoreProviderMetadata::discover(&issuer_url, http_client).map_err(|err| {
            let unavailable = match &err {
                DiscoveryError::Request(_) => true,
                DiscoveryError::Response(status, ..) => status.is_server_error(),
                _ => false,
            };
            let err = anyhow::Error::new(err)
                .context(format!("OIDC discovery failed for {}", issuer_url.url()));
            if unavailable {
                OidcError::Unavailable(err)
            } else {
                OidcError::Config(err)
            }
        })?;

    let client = CoreClient::from_provider_metadata(
        provider_metadata,
        ClientId::new(config().oidc_client_id.to_string()),
        None,
    )
    .set_redirect_uri(
        RedirectUrl::new(redirect_url)
            .context("invalid OIDC redirect URL")
            .map_err(OidcError::Config)?,
    );

    let (pkce_challenge, pkce_verifier) = PkceCodeChallenge::new_random_sha256();

    let auth_request = client
        .authorize_url(
            CoreAuthenticationFlow::AuthorizationCode,
            CsrfToken::new_random,
            Nonce::new_random,
        )
        .set_pkce_challenge(pkce_challenge)
        .add_scope(Scope::new(config().oidc_scopes.to_string()));

    let (auth_url, csrf_token, nonce) = auth_request.url();

    if let Err(err) = webbrowser::open(auth_url.as_str()) {
        warn!(
            error = &err as &dyn std::error::Error,
            "failed to open browser for OIDC login"
        );
        eprintln!("Could not open your browser automatically.");
    }
    eprintln!("To log in, open this URL in your browser:\n\n    {auth_url}\n");

    let (tx, rx) = mpsc::channel::<CallbackQuery>();
    spawn_callback_server(listener, tx);

    let callback = recv_with_timeout(rx, timeout)?;

    if callback.state.as_str() != csrf_token.secret() {
        return Err(OidcError::StateMismatch);
    }

    let code = match (callback.code, callback.error) {
        (_, Some(error)) => {
            let description = callback.error_description.unwrap_or_default();
            let err = anyhow!(
                "authorization request rejected by identity provider: {error}: {description}"
            );
            // RFC 6749 §4.1.2.1 / OIDC Core §3.1.2.6 error codes. Transient server-side
            // failures are Unavailable; the user denying/cancelling or the IdP requiring
            // further interaction is Denied; everything else (invalid_request,
            // unauthorized_client, unsupported_response_type, invalid_scope,
            // invalid_request_uri, request_not_supported, ...) stays Config.
            return Err(match error.as_str() {
                "server_error" | "temporarily_unavailable" => OidcError::Unavailable(err),
                "access_denied"
                | "login_required"
                | "interaction_required"
                | "consent_required"
                | "account_selection_required" => OidcError::Denied(err),
                _ => OidcError::Config(err),
            });
        }
        (Some(code), None) => code,
        (None, None) => {
            return Err(OidcError::Internal(anyhow!(
                "OIDC callback contained neither code nor error"
            )));
        }
    };

    let token_response: CoreTokenResponse = client
        .exchange_code(AuthorizationCode::new(code))
        .set_pkce_verifier(pkce_verifier)
        .request(http_client)
        .map_err(|err| {
            let unavailable = matches!(err, RequestTokenError::Request(_));
            let err = anyhow::Error::new(err).context("token exchange failed");
            if unavailable {
                OidcError::Unavailable(err)
            } else {
                OidcError::Config(err)
            }
        })?;

    let id_token: &CoreIdToken = token_response
        .extra_fields()
        .id_token()
        .ok_or_else(|| OidcError::Config(anyhow!("missing id_token")))?;

    let claims = id_token
        .claims(
            &client
                .id_token_verifier()
                .set_other_audience_verifier_fn(|aud| **aud == TRUSTED_AUDIENCE),
            &nonce,
        )
        .context("ID token validation failed")
        .map_err(OidcError::Config)?;

    if claims.issuer().url() != issuer_url.url() {
        return Err(OidcError::Config(anyhow!(
            "ID token validation failed: issuer mismatch"
        )));
    }

    let access_token = token_response.access_token().secret().to_string();
    let id_token = id_token.to_string();
    let refresh_token = token_response
        .refresh_token()
        .map(|token| token.secret().to_string());

    Ok(OidcTokens {
        access_token,
        id_token,
        refresh_token,
    })
}

fn spawn_callback_server(listener: TcpListener, tx: Sender<CallbackQuery>) {
    thread::spawn(move || {
        if let Err(err) = handle_callback(listener, tx) {
            error!(
                error = &*err as &dyn std::error::Error,
                "OIDC callback server failed"
            );
        }
    });
}

fn handle_callback(listener: TcpListener, tx: Sender<CallbackQuery>) -> anyhow::Result<()> {
    for stream in listener.incoming() {
        let mut stream = match stream {
            Ok(stream) => stream,
            Err(err) => {
                warn!(
                    error = &err as &dyn std::error::Error,
                    "failed to accept OIDC callback connection"
                );
                continue;
            }
        };
        if let Err(err) = stream
            .set_read_timeout(Some(CALLBACK_IO_TIMEOUT))
            .and_then(|()| stream.set_write_timeout(Some(CALLBACK_IO_TIMEOUT)))
        {
            warn!(
                error = &err as &dyn std::error::Error,
                "failed to set timeouts on OIDC callback connection"
            );
            continue;
        }

        let mut buffer = [0u8; 4096];
        let bytes_read = match stream.read(&mut buffer) {
            Ok(0) => continue,
            Ok(n) => n,
            Err(err) => {
                // Includes timeouts from idle connections such as speculative preconnects.
                warn!(
                    error = &err as &dyn std::error::Error,
                    "failed to read OIDC callback request"
                );
                continue;
            }
        };

        let request = String::from_utf8_lossy(&buffer[..bytes_read]);
        let request_line = request.lines().next().unwrap_or("");
        let path = request_line.split_whitespace().nth(1).unwrap_or("/");

        let query = Url::parse(&format!("http://localhost{path}"))
            .context("invalid callback URL")
            .and_then(|url| {
                serde_urlencoded::from_str::<CallbackQuery>(url.query().unwrap_or(""))
                    .context("invalid OIDC callback query")
            });

        let (status, response_body) = match &query {
            Ok(CallbackQuery { error: None, .. }) => (
                "200 OK",
                "<html><body><h2>Login complete</h2><p>You can close this window.</p></body></html>",
            ),
            _ => (
                "400 Bad Request",
                "<html><body><h2>Login failed</h2><p>You can close this window and return to Franklyn Sentinel.</p></body></html>",
            ),
        };
        let response = format!(
            "HTTP/1.1 {status}\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\n\r\n{}",
            response_body.len(),
            response_body
        );

        if let Err(err) = stream.write_all(response.as_bytes()) {
            warn!(
                error = &err as &dyn std::error::Error,
                "failed to write OIDC callback response"
            );
        }

        match query {
            Ok(query) => {
                let _ = tx.send(query);
                break;
            }
            Err(err) => {
                // Not a valid callback (e.g. favicon or stray request); keep waiting.
                warn!(
                    error = &*err as &dyn std::error::Error,
                    "ignoring invalid OIDC callback request"
                );
            }
        }
    }

    Ok(())
}

fn bind_free_port() -> Result<(u16, TcpListener), std::io::Error> {
    loop {
        let listener = TcpListener::bind("127.0.0.1:0")?;
        let port = listener.local_addr()?.port();
        if port > 1024 {
            return Ok((port, listener));
        }
    }
}

fn recv_with_timeout(
    rx: Receiver<CallbackQuery>,
    timeout: Duration,
) -> Result<CallbackQuery, OidcError> {
    match rx.recv_timeout(timeout) {
        Ok(callback) => Ok(callback),
        Err(mpsc::RecvTimeoutError::Timeout) => Err(OidcError::Timeout),
        Err(mpsc::RecvTimeoutError::Disconnected) => Err(OidcError::Internal(anyhow!(
            "callback server stopped without a callback"
        ))),
    }
}
