//! The bell of the web app, read by the app itself: `GET /api/me/notifications`
//! on the user's server with the window's own session cookie. Its count goes
//! to the tray icon; what is new since the last read becomes a notification
//! of the system, which opens the page the bell's item opens.

use std::collections::HashSet;
use std::time::Duration;

use serde::Deserialize;
use url::Url;

use crate::i18n::Lang;

/// What the app reads of the bell (api/openapi.yaml, `Bell`); the rest is ignored.
#[derive(Debug, Clone, Default, PartialEq, Deserialize)]
pub struct Bell {
    pub count: u64,
    pub suggestions: Suggestions,
    pub notifications: Vec<Notification>,
}

#[derive(Debug, Clone, Default, PartialEq, Deserialize)]
pub struct Suggestions {
    pub titles: u64,
    pub recent: Vec<Recent>,
}

#[derive(Debug, Clone, PartialEq, Deserialize)]
pub struct Recent {
    pub id: String,
    pub title: String,
    pub year: Option<i32>,
}

#[derive(Debug, Clone, PartialEq, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Notification {
    pub id: i64,
    pub kind: String,
    pub server: Option<String>,
    pub account: Option<String>,
    pub account_id: Option<i64>,
    pub titles: Option<u64>,
}

/// What the bell held at the last read: the app tells only what is new.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct Seen {
    notifications: HashSet<i64>,
    titles: HashSet<String>,
}

impl Seen {
    pub fn of(bell: &Bell) -> Seen {
        Seen {
            notifications: bell.notifications.iter().map(|n| n.id).collect(),
            titles: bell
                .suggestions
                .recent
                .iter()
                .map(|r| r.id.clone())
                .collect(),
        }
    }
}

/// One notification of the system: its texts and the web app's page it opens.
#[derive(Debug, Clone, PartialEq)]
pub struct News {
    pub title: String,
    pub body: String,
    pub path: String,
}

/// What is new in `bell` since `seen`: each new notification of the bell, and
/// one for the titles new among the newest suggestions. Nothing when there was
/// no read before (the app's start, a sign-in, another server): what waited
/// then is not news.
pub fn news(seen: Option<&Seen>, bell: &Bell, lang: Lang) -> Vec<News> {
    let Some(seen) = seen else {
        return Vec::new();
    };
    let mut out: Vec<News> = bell
        .notifications
        .iter()
        .filter(|n| !seen.notifications.contains(&n.id))
        .filter_map(|n| notification_news(n, lang))
        .collect();
    let new: Vec<&Recent> = bell
        .suggestions
        .recent
        .iter()
        .filter(|r| !seen.titles.contains(&r.id))
        .collect();
    if !new.is_empty() {
        let mut names: Vec<String> = new.iter().take(3).map(|r| name(r)).collect();
        if new.len() > 3 {
            names.push(lang.more((new.len() - 3) as u64));
        }
        out.push(News {
            title: lang.suggestions(bell.suggestions.titles),
            body: names.join(", "),
            path: "/media/sync".to_owned(),
        });
    }
    out
}

fn name(r: &Recent) -> String {
    match r.year {
        Some(year) => format!("{} ({year})", r.title),
        None => r.title.clone(),
    }
}

/// A notification of the bell as the bell's list shows it, and where it leads.
fn notification_news(n: &Notification, lang: Lang) -> Option<News> {
    let (title, body, path) = match n.kind.as_str() {
        "import_ready" => (
            lang.import_ready(n.account.as_deref()),
            lang.import_ready_text(n.titles.unwrap_or(0)),
            match n.account_id {
                Some(id) => format!("/media/import/{id}"),
                None => "/settings/media".to_owned(),
            },
        ),
        "plex_signin" => {
            let (title, body) = lang.plex_signin(n.account.as_deref());
            (title, body, "/settings/media".to_owned())
        }
        "server_down" => {
            let (title, body) = lang.server_down(n.server.as_deref());
            (title, body, "/settings/media".to_owned())
        }
        // A kind this version doesn't know yet: counted, but not told.
        _ => return None,
    };
    Some(News { title, body, path })
}

/// What a read of the bell came to.
#[derive(Debug)]
pub enum Read {
    Bell(Bell),
    /// No session (signed out, or never signed in): nothing waits for anyone.
    SignedOut,
    /// The server didn't answer as it should; the last count stands.
    Failed,
}

/// Reads the bell at `server` with the session's `cookie` (the `Cookie`
/// header the window would send). Never follows a redirect, so the cookie
/// goes to the server's origin only.
pub async fn read(server: &Url, cookie: &str, lang: Lang) -> Read {
    let Ok(client) = reqwest::Client::builder()
        .timeout(Duration::from_secs(15))
        .redirect(reqwest::redirect::Policy::none())
        .build()
    else {
        return Read::Failed;
    };
    let Ok(mut url) = server.join("api/me/notifications") else {
        return Read::Failed;
    };
    url.query_pairs_mut().append_pair("lang", lang.code());
    let response = match client
        .get(url)
        .header("Accept", "application/json")
        .header("Cookie", cookie)
        .send()
        .await
    {
        Ok(response) => response,
        Err(_) => return Read::Failed,
    };
    match response.status() {
        reqwest::StatusCode::OK => match response.bytes().await {
            Ok(body) => serde_json::from_slice(&body).map_or(Read::Failed, Read::Bell),
            Err(_) => Read::Failed,
        },
        reqwest::StatusCode::UNAUTHORIZED => Read::SignedOut,
        _ => Read::Failed,
    }
}

/// The `Cookie` header of the window's cookies for the server.
pub fn cookie_header<'a>(cookies: impl IntoIterator<Item = (&'a str, &'a str)>) -> String {
    cookies
        .into_iter()
        .map(|(name, value)| format!("{name}={value}"))
        .collect::<Vec<_>>()
        .join("; ")
}

#[cfg(test)]
mod tests {
    use super::*;
    use tokio::io::{AsyncReadExt, AsyncWriteExt};
    use tokio::net::TcpListener;

    fn bell(json: serde_json::Value) -> Bell {
        serde_json::from_value(json).unwrap()
    }

    fn example() -> Bell {
        bell(serde_json::json!({
            "count": 3,
            "suggestions": {
                "titles": 2,
                "recent": [
                    { "id": "n8q90q3jgz", "type": "movie", "title": "Example movie", "year": 2014, "posterPath": "/example.jpg" },
                    { "id": "s3w8k1d0pa", "type": "series", "title": "Example series", "year": null, "posterPath": "" }
                ]
            },
            "notifications": [
                { "id": 8, "kind": "server_down", "createdAt": "2026-12-09T09:00:00.000Z", "server": "Example Home", "account": null, "accountId": null, "titles": null }
            ]
        }))
    }

    #[test]
    fn what_waits_at_the_first_read_is_not_news() {
        assert!(news(None, &example(), Lang::En).is_empty());
        let seen = Seen::of(&example());
        assert!(news(Some(&seen), &example(), Lang::En).is_empty());
    }

    #[test]
    fn a_new_notification_is_told_with_the_bells_texts_and_page() {
        let seen = Seen::of(&example());
        let mut now = example();
        now.notifications.push(Notification {
            id: 9,
            kind: "import_ready".into(),
            server: None,
            account: Some("example_user".into()),
            account_id: Some(1),
            titles: Some(214),
        });
        now.notifications.push(Notification {
            id: 10,
            kind: "plex_signin".into(),
            server: None,
            account: None,
            account_id: None,
            titles: None,
        });
        now.notifications.push(Notification {
            id: 11,
            kind: "something_later".into(),
            server: None,
            account: None,
            account_id: None,
            titles: None,
        });
        assert_eq!(
            news(Some(&seen), &now, Lang::En),
            vec![
                News {
                    title: "Plex is read: example_user".into(),
                    body: "214 titles are ready to import.".into(),
                    path: "/media/import/1".into(),
                },
                News {
                    title: "Plex signed you out".into(),
                    body: "Plex no longer accepts Framepage’s sign-in for your Plex account. Connect it again in your settings.".into(),
                    path: "/settings/media".into(),
                },
            ]
        );
    }

    #[test]
    fn new_suggestions_are_one_notification_with_their_names() {
        let seen = Seen::of(&example());
        let mut now = example();
        now.suggestions.titles = 7;
        for (i, title) in ["One", "Two", "Three", "Four", "Five"].iter().enumerate() {
            now.suggestions.recent.insert(
                i,
                Recent {
                    id: format!("new{i}"),
                    title: (*title).into(),
                    year: (i == 0).then_some(2020),
                },
            );
        }
        now.suggestions.recent.truncate(5);
        assert_eq!(
            news(Some(&seen), &now, Lang::Ru),
            vec![News {
                title: "Plex: предложения для 7 тайтлов".into(),
                body: "One (2020), Two, Three, и ещё 2 тайтла".into(),
                path: "/media/sync".into(),
            }]
        );
    }

    #[test]
    fn a_notification_gone_and_a_title_gone_are_not_news() {
        let seen = Seen::of(&example());
        let mut now = example();
        now.notifications.clear();
        now.suggestions.recent.pop();
        assert!(news(Some(&seen), &now, Lang::En).is_empty());
    }

    #[test]
    fn the_cookie_header() {
        assert_eq!(
            cookie_header([("framepage_session", "abc"), ("other", "1")]),
            "framepage_session=abc; other=1"
        );
    }

    /// A one-shot HTTP server: answers with `status` and `body`, and hands
    /// back the request it got.
    async fn serve(
        status: &'static str,
        body: &'static str,
    ) -> (Url, tokio::task::JoinHandle<String>) {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        let task = tokio::spawn(async move {
            let (mut socket, _) = listener.accept().await.unwrap();
            let mut buf = vec![0u8; 8192];
            let n = socket.read(&mut buf).await.unwrap();
            let response = format!(
                "HTTP/1.1 {status}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                body.len()
            );
            socket.write_all(response.as_bytes()).await.unwrap();
            let _ = socket.shutdown().await;
            String::from_utf8_lossy(&buf[..n]).into_owned()
        });
        (Url::parse(&format!("http://{addr}/")).unwrap(), task)
    }

    #[tokio::test]
    async fn reads_the_bell_with_the_session_cookie() {
        let (server, request) = serve(
            "200 OK",
            r#"{"count":1,"suggestions":{"titles":1,"recent":[{"id":"a","type":"movie","title":"A","year":null,"posterPath":""}]},"notifications":[]}"#,
        )
        .await;
        let Read::Bell(bell) = read(&server, "framepage_session=abc", Lang::De).await else {
            panic!("no bell");
        };
        assert_eq!(bell.count, 1);
        assert_eq!(bell.suggestions.recent[0].id, "a");
        let request = request.await.unwrap();
        assert!(
            request.starts_with("GET /api/me/notifications?lang=de HTTP/1.1\r\n"),
            "{request}"
        );
        assert!(
            request
                .to_ascii_lowercase()
                .contains("\r\ncookie: framepage_session=abc\r\n"),
            "{request}"
        );
    }

    #[tokio::test]
    async fn signed_out_redirected_and_broken_answers() {
        let (server, _) = serve(
            "401 Unauthorized",
            r#"{"error":{"code":"unauthenticated"}}"#,
        )
        .await;
        assert!(matches!(read(&server, "", Lang::En).await, Read::SignedOut));
        // A redirect is never followed: the cookie stays with the server.
        let (server, _) = serve("302 Found\r\nLocation: http://example.com/", "").await;
        assert!(matches!(read(&server, "x=1", Lang::En).await, Read::Failed));
        let (server, _) = serve("200 OK", "<html></html>").await;
        assert!(matches!(read(&server, "x=1", Lang::En).await, Read::Failed));
        let (server, _) = serve("500 Internal Server Error", "{}").await;
        assert!(matches!(read(&server, "x=1", Lang::En).await, Read::Failed));
    }
}
