//! The server's address: what the user typed turned into the server's origin,
//! and the check that a Framepage server answers there (`GET /api/health`).

use std::time::Duration;

use serde::Serialize;
use url::Url;

/// Why an address was not taken. The address screen shows a text per code.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum AddressError {
    /// Nothing was typed.
    Empty,
    /// Not an http or https address with a host.
    Invalid,
    /// Nothing answers there (no connection, a timeout, a TLS error).
    Unreachable,
    /// Something answers, but not as Framepage does.
    NotFramepage,
    /// The address couldn't be written to the app's settings.
    SaveFailed,
}

/// Turns what the user typed into the server's origin (`https://host:port/`).
/// Without a scheme `https://` is assumed; only http and https are taken.
/// A path is dropped: the web app lives at the root of its server.
pub fn normalize(input: &str) -> Result<Url, AddressError> {
    let input = input.trim();
    if input.is_empty() {
        return Err(AddressError::Empty);
    }
    let with_scheme = if input.contains("://") {
        input.to_owned()
    } else {
        format!("https://{input}")
    };
    let url = Url::parse(&with_scheme).map_err(|_| AddressError::Invalid)?;
    if !matches!(url.scheme(), "http" | "https")
        || url.host_str().is_none_or(str::is_empty)
        || !url.username().is_empty()
        || url.password().is_some()
    {
        return Err(AddressError::Invalid);
    }
    origin(&url).ok_or(AddressError::Invalid)
}

/// The origin of a URL as a URL with the path `/`.
pub fn origin(url: &Url) -> Option<Url> {
    let origin = url.origin();
    if !origin.is_tuple() {
        return None;
    }
    Url::parse(&format!("{}/", origin.ascii_serialization())).ok()
}

/// Asks `GET /api/health` at the server. Redirects are followed (a proxy that
/// sends http to https), never from https down to http; the answer is
/// Framepage's when it is a 200 with `{"status": "ok"}`. Returns the origin
/// that answered, which is the one to keep.
pub async fn check(server: &Url) -> Result<Url, AddressError> {
    let client = reqwest::Client::builder()
        .timeout(Duration::from_secs(10))
        .connect_timeout(Duration::from_secs(8))
        .redirect(reqwest::redirect::Policy::custom(|attempt| {
            let downgrade = attempt
                .previous()
                .last()
                .is_some_and(|p| p.scheme() == "https")
                && attempt.url().scheme() != "https";
            if downgrade || attempt.previous().len() >= 5 {
                attempt.stop()
            } else {
                attempt.follow()
            }
        }))
        .build()
        .map_err(|_| AddressError::Unreachable)?;
    let health = server
        .join("api/health")
        .map_err(|_| AddressError::Invalid)?;
    let response = client
        .get(health)
        .header("Accept", "application/json")
        .send()
        .await
        .map_err(|_| AddressError::Unreachable)?;
    if response.status() != reqwest::StatusCode::OK {
        return Err(AddressError::NotFramepage);
    }
    let answered = origin(response.url()).ok_or(AddressError::NotFramepage)?;
    let body = response
        .bytes()
        .await
        .map_err(|_| AddressError::Unreachable)?;
    if is_framepage_health(&body) {
        Ok(answered)
    } else {
        Err(AddressError::NotFramepage)
    }
}

/// Is this the body of Framepage's `/api/health` (`{"status": "ok", "version": …}`)?
pub fn is_framepage_health(body: &[u8]) -> bool {
    let Ok(serde_json::Value::Object(map)) = serde_json::from_slice::<serde_json::Value>(body)
    else {
        return false;
    };
    map.get("status").and_then(|s| s.as_str()) == Some("ok") && map.contains_key("version")
}

#[cfg(test)]
mod tests {
    use super::*;
    use tokio::io::{AsyncReadExt, AsyncWriteExt};
    use tokio::net::TcpListener;

    #[test]
    fn normalize_adds_https_and_keeps_only_the_origin() {
        let cases = [
            ("framepage.example.com", "https://framepage.example.com/"),
            (
                "  https://framepage.example.com/movies/abc?x=1  ",
                "https://framepage.example.com/",
            ),
            (
                "http://framepage.local:4080",
                "http://framepage.local:4080/",
            ),
            (
                "HTTP://Framepage.Example.com",
                "http://framepage.example.com/",
            ),
            (
                "https://framepage.example.com:443/",
                "https://framepage.example.com/",
            ),
            (
                "http://[2001:db8::1]:4080/",
                "http://[2001:db8::1]:4080/",
            ),
            ("framepage-box:4080", "https://framepage-box:4080/"),
        ];
        for (input, want) in cases {
            assert_eq!(
                normalize(input).map(|u| u.to_string()),
                Ok(want.to_owned()),
                "{input}"
            );
        }
    }

    #[test]
    fn normalize_refuses_what_is_not_a_web_address() {
        assert_eq!(normalize("   "), Err(AddressError::Empty));
        for input in [
            "ftp://framepage.example.com",
            "file:///etc/passwd",
            "javascript:alert(1)",
            "https://",
            "https://user:secret@framepage.example.com",
            "http://exa mple.com",
        ] {
            assert_eq!(normalize(input), Err(AddressError::Invalid), "{input}");
        }
    }

    #[test]
    fn health_body_must_be_framepages() {
        assert!(is_framepage_health(br#"{"status":"ok","version":null}"#));
        assert!(is_framepage_health(
            br#"{"status":"ok","version":"v1.2.3"}"#
        ));
        assert!(!is_framepage_health(br#"{"status":"ok"}"#));
        assert!(!is_framepage_health(br#"{"status":"down","version":null}"#));
        assert!(!is_framepage_health(b"<html>ok</html>"));
        assert!(!is_framepage_health(b""));
    }

    /// A one-shot HTTP server that answers every request with `response`.
    async fn serve(response: &'static str) -> Url {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        tokio::spawn(async move {
            while let Ok((mut socket, _)) = listener.accept().await {
                let mut buf = [0u8; 4096];
                let _ = socket.read(&mut buf).await;
                let _ = socket.write_all(response.as_bytes()).await;
                let _ = socket.shutdown().await;
            }
        });
        Url::parse(&format!("http://{addr}/")).unwrap()
    }

    #[tokio::test]
    async fn check_accepts_framepage() {
        let body = r#"{"status":"ok","version":null}"#;
        let response: &'static str = Box::leak(
            format!("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}", body.len())
                .into_boxed_str(),
        );
        let url = serve(response).await;
        assert_eq!(check(&url).await, Ok(url));
    }

    #[tokio::test]
    async fn check_tells_apart_other_servers_and_silence() {
        let url =
            serve("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n").await;
        assert_eq!(check(&url).await, Err(AddressError::NotFramepage));

        let url =
            serve("HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}").await;
        assert_eq!(check(&url).await, Err(AddressError::NotFramepage));

        // A port nothing listens on: bind one, then free it.
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        drop(listener);
        let url = Url::parse(&format!("http://{addr}/")).unwrap();
        assert_eq!(check(&url).await, Err(AddressError::Unreachable));
    }
}
