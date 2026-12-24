use std::{borrow::Cow, sync::Arc};

use sentry::protocol::Event;

const DSN: &str =
    "https://de9d7c4114ec43b0897ec196d688f51a@franklyn.htl-leonding.ac.at/glitchtip/1";

pub fn init() -> sentry::ClientInitGuard {
    let options = sentry::ClientOptions {
        release: Some(format!("franklyn-sentinel@{}", crate::VERSION).into()),
        environment: Some("production".into()),
        enable_logs: true,
        traces_sample_rate: 0.1,
        attach_stacktrace: true,
        in_app_include: vec!["franklyn_sentinel"],
        before_send: Some(Arc::new(set_fingerprint)),
        ..Default::default()
    };

    sentry::init((DSN, options))
}

/// Issue = innermost own function + the constant log message.
fn set_fingerprint(mut event: Event<'static>) -> Option<Event<'static>> {
    let mut msg = None;
    if let Some(exc) = event.exception.values.last_mut()
        && exc.mechanism.as_ref().and_then(|m| m.synthetic) == Some(true)
    {
        // GlitchTip titles synthetic exceptions by function name; make the message the title instead
        msg = exc.value.take();
        exc.ty = msg.clone().unwrap_or_default();
        exc.mechanism = None;
    }
    let mut fp = vec![Cow::Borrowed("{{ default }}")];
    if let Some(m) = msg {
        fp.push(Cow::Owned(m));
        // opt-in per log call: `tags.group_by_error = true`
        if event.tags.remove("group_by_error").is_some() {
            let values = &mut event.exception.values;
            if let Some(i) = values.len().checked_sub(2) {
                let ty = values[i].ty.clone();
                fp.push(Cow::Owned(ty.clone()));
                // title becomes "<message>: <variant>"
                if let Some(top) = values.last_mut() {
                    top.value = Some(ty);
                }
            }
        }
    }
    event.fingerprint = Cow::Owned(fp);
    Some(event)
}
