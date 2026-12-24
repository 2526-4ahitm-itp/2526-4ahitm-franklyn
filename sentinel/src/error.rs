use std::{error::Error, fmt::Display, io::IsTerminal as _};

#[derive(Debug, Default)]
pub struct UserError {
    pub title: &'static str,
    pub description: Option<String>,
    pub code: &'static str,
    pub err: Option<anyhow::Error>,
}

impl UserError {
    pub fn new(code: &'static str, title: &'static str, description: String) -> Self {
        Self {
            code,
            title,
            description: Some(description),
            err: None,
        }
    }

    pub fn new_short(code: &'static str, title: &'static str) -> Self {
        Self {
            code,
            title,
            description: None,
            err: None,
        }
    }

    pub fn internal(code: &'static str) -> Self {
        Self {
            code,
            title: "Internal Error",
            description: Some(
                "Try to restart Franklyn!\n\
                If this happens again, ask your teacher or system administrator for help"
                    .to_string(),
            ),
            err: None,
        }
    }

    pub fn with_err(mut self, err: impl Into<anyhow::Error>) -> Self {
        self.err = Some(err.into());
        self
    }
}

impl Display for UserError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        let color = std::io::stderr().is_terminal()
            && std::env::var_os("NO_COLOR").is_none_or(|v| v.is_empty());
        let (red, yellow, magenta, dim, bold, reset) = if color {
            (
                "\x1b[31m", "\x1b[33m", "\x1b[35m", "\x1b[2m", "\x1b[1m", "\x1b[m",
            )
        } else {
            ("", "", "", "", "", "")
        };

        // admin report first (scrolls away), user box last (stays visible)
        if let Some(err) = &self.err {
            writeln!(
                f,
                "\n{magenta}───── detailed error report for an administrator ─────────────────────{reset}"
            )?;
            writeln!(f, "{dim}{err:?}{reset}")?;
        }

        // (plain text, style): the width is measured without ANSI codes
        let mut lines: Vec<(String, &str)> = vec![(format!("✖ Error: {}", self.title), red)];
        if let Some(description) = &self.description {
            lines.push((String::new(), ""));
            lines.extend(description.lines().map(|l| (l.to_string(), bold)));
        }
        lines.push((String::new(), ""));
        lines.push((format!("Error Code: {}", self.code), yellow));
        if self.err.is_some() {
            lines.push(("The detailed error can be found above".to_string(), dim));
        }

        let width = lines
            .iter()
            .map(|(l, _)| l.chars().count())
            .max()
            .unwrap_or(0);
        writeln!(f, "\n{red}╭{}╮{reset}", "─".repeat(width + 2))?;
        for (line, style) in &lines {
            let pad = width - line.chars().count();
            writeln!(
                f,
                "{red}│{reset} {style}{line}{reset}{} {red}│{reset}",
                " ".repeat(pad)
            )?;
        }
        write!(f, "{red}╰{}╯{reset}", "─".repeat(width + 2))
    }
}

impl Error for UserError {}
