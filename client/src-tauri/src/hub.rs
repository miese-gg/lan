//! Talking to a hub with signed requests (NIP-98, see auth/nip98.md in the spec).

use std::time::{Duration, SystemTime, UNIX_EPOCH};

use base64::prelude::{BASE64_STANDARD, Engine};
use reqwest::{Method, RequestBuilder, StatusCode, Url};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use sha2::{Digest, Sha256};

use crate::keys::{Key, hex};
use crate::manifest::is_hex;

/// How far the hub accepts another clock to be off, in seconds.
const CLOCK_TOLERANCE: i64 = 60;

/// The largest picture a hub accepts, in bytes.
const MAX_PICTURE: u64 = 2 << 20;

/// What went wrong, as a code the interface turns into a sentence. Either one of the hub's own
/// error codes or one of those below.
#[derive(Debug, Clone, PartialEq, Serialize)]
pub struct Failure {
    pub code: String,
}

impl Failure {
    pub const OFFLINE: &str = "offline";
    pub const NOT_A_HUB: &str = "not_a_hub";
    pub const INVALID_ADDRESS: &str = "invalid_address";
    pub const WRONG_CLOCK: &str = "wrong_clock";
    pub const NICKNAME_TAKEN: &str = "nickname_taken";

    pub fn new(code: impl Into<String>) -> Self {
        Self { code: code.into() }
    }
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct Identity {
    pub user_id: String,
    pub active_pubkey: String,
    pub nickname: String,
    pub role: String,
}

pub struct NewAccount<'a> {
    pub invite_code: &'a str,
    pub nickname: &'a str,
    pub ncryptsec: &'a str,
}

/// Where a hub is. Requests go to the address the user entered, but signatures name the
/// hub's own public address.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct Address {
    pub entered: String,
    pub public_url: String,
    /// The hub's own key, remembered at the first contact. Only it may sign updates of this client.
    #[serde(default)]
    pub hub_pubkey: Option<String>,
}

#[derive(Clone)]
pub struct Client(reqwest::Client);

impl Client {
    pub fn new() -> Self {
        let client = reqwest::Client::builder()
            .no_proxy() // The hub is on the same network.
            .redirect(reqwest::redirect::Policy::none())
            .connect_timeout(Duration::from_secs(5))
            .timeout(Duration::from_secs(30))
            .build()
            .expect("the settings are valid");
        Self(client)
    }

    /// Asks an address whether it is a hub, and compares the clocks.
    pub async fn discover(&self, entered: &str) -> Result<Address, Failure> {
        let entered = parse_origin(entered)?;
        let response = self.0.get(format!("{entered}/api/meta")).send().await.map_err(offline)?;
        let not_a_hub = || Failure::new(Failure::NOT_A_HUB);
        if !response.status().is_success() {
            return Err(not_a_hub());
        }
        let hub_time = response.headers().get("date").and_then(|date| date.to_str().ok()).and_then(parse_http_date);
        let meta: Value = response.json().await.map_err(|_| not_a_hub())?;
        let supported = meta["protocol_versions"]
            .as_array()
            .is_some_and(|versions| versions.iter().any(|version| version.as_str().is_some_and(|text| text.starts_with("1."))));
        let public_url = meta["canonical_public_url"].as_str().ok_or_else(not_a_hub)?;
        if !supported {
            return Err(not_a_hub());
        }
        if hub_time.is_some_and(|time| (time - now()).abs() > CLOCK_TOLERANCE) {
            return Err(Failure::new(Failure::WRONG_CLOCK));
        }
        let hub_pubkey = meta["hub_pubkey"].as_str().filter(|key| is_hex(key, 64)).map(str::to_owned);
        Ok(Address { entered, public_url: parse_origin(public_url).map_err(|_| not_a_hub())?, hub_pubkey })
    }

    pub async fn register(&self, address: &Address, key: &Key, account: NewAccount<'_>) -> Result<Identity, Failure> {
        let body = json!({
            "invite_code": account.invite_code,
            "pubkey": key.public_hex(),
            "nickname": account.nickname,
            "ncryptsec": account.ncryptsec,
            // Voice does not exist yet. The hub forgets this secret, and the app will send a
            // new one once there is something to use it for.
            "mumble_secret": random_secret(),
        });
        let result = self.send(address, key, Method::POST, "/api/v1/auth/register", Some(&body)).await;
        let value =
            result.map_err(|(status, failure)| if status == Some(409) { Failure::new(Failure::NICKNAME_TAKEN) } else { failure })?;
        serde_json::from_value(value).map_err(|_| Failure::new(Failure::NOT_A_HUB))
    }

    pub async fn me(&self, address: &Address, key: &Key) -> Result<Identity, Failure> {
        let value = self.get(address, key, "/api/v1/auth/me").await?;
        serde_json::from_value(value).map_err(|_| Failure::new(Failure::NOT_A_HUB))
    }

    /// Reads something from the hub. `target` is the path with its query.
    pub async fn get(&self, address: &Address, key: &Key, target: &str) -> Result<Value, Failure> {
        self.send(address, key, Method::GET, target, None).await.map_err(|(_, failure)| failure)
    }

    /// Reads a part of a file. The caller must compare its content with a signed hash.
    pub async fn get_range(&self, address: &Address, key: &Key, target: &str, start: u64, length: u64) -> Result<Vec<u8>, Failure> {
        let request = self
            .signed(address, key, Method::GET, target, None)
            .header("Range", format!("bytes={start}-{}", start + length - 1))
            .timeout(Duration::from_secs(300));
        let response = request.send().await.map_err(offline)?;
        let status = response.status();
        if status != StatusCode::PARTIAL_CONTENT {
            let answer: Value = response.json().await.unwrap_or_default();
            return Err(Failure::new(answer["error"].as_str().unwrap_or(Failure::NOT_A_HUB)));
        }
        // A longer answer than requested would only waste memory.
        if response.content_length() != Some(length) {
            return Err(Failure::new(Failure::NOT_A_HUB));
        }
        Ok(response.bytes().await.map_err(offline)?.into())
    }

    /// Loads a picture as a data URL and checks that it is the one the hash stands for.
    pub async fn get_picture(&self, address: &Address, key: &Key, hash: &str) -> Result<String, Failure> {
        let response = self.signed(address, key, Method::GET, &format!("/api/v1/pictures/{hash}"), None).send().await.map_err(offline)?;
        if !response.status().is_success() {
            let answer: Value = response.json().await.unwrap_or_default();
            return Err(Failure::new(answer["error"].as_str().unwrap_or(Failure::NOT_A_HUB)));
        }
        let mime = response.headers().get("content-type").and_then(|mime| mime.to_str().ok()).unwrap_or_default().to_owned();
        let known = ["image/jpeg", "image/png"].contains(&mime.as_str());
        if !known || response.content_length().is_none_or(|length| length > MAX_PICTURE) {
            return Err(Failure::new(Failure::NOT_A_HUB));
        }
        let content = response.bytes().await.map_err(offline)?;
        if hex(&Sha256::digest(&content)) != hash {
            return Err(Failure::new("damaged_download"));
        }
        Ok(format!("data:{mime};base64,{}", BASE64_STANDARD.encode(content)))
    }

    /// Prepares a request with its signature. A body must be added unchanged.
    fn signed(&self, address: &Address, key: &Key, method: Method, target: &str, body: Option<&[u8]>) -> RequestBuilder {
        // The URL that is sent and the one that is signed must be spelled the same.
        let url = Url::parse(&format!("{}{target}", address.entered)).expect("the parts are checked");
        let signed_url = format!("{}{}", address.public_url, &url[url::Position::BeforePath..url::Position::AfterQuery]);
        let authorization = authorize(key, method.as_str(), &signed_url, body, now());
        self.0.request(method, url).header("Authorization", authorization)
    }

    /// Sends any request, so that tests can publish games.
    #[cfg(test)]
    pub async fn send_raw(
        &self,
        address: &Address,
        key: &Key,
        method: Method,
        target: &str,
        body: Vec<u8>,
        offset: Option<u64>,
    ) -> (u16, Value) {
        let mut request = self.signed(address, key, method, target, Some(&body)).header("Content-Length", body.len());
        if let Some(offset) = offset {
            request = request.header("Upload-Offset", offset);
        }
        let response = request.body(body).send().await.unwrap();
        (response.status().as_u16(), response.json().await.unwrap())
    }

    async fn send(
        &self,
        address: &Address,
        key: &Key,
        method: Method,
        target: &str,
        body: Option<&Value>,
    ) -> Result<Value, (Option<u16>, Failure)> {
        let body = body.map(|value| serde_json::to_vec(value).expect("the body is plain data"));
        let mut request = self.signed(address, key, method, target, body.as_deref());
        if let Some(body) = body {
            request = request.header("Content-Type", "application/json").body(body);
        }
        read_answer(request).await
    }

    /// Changes something on the hub. Large files may take the hub a while.
    pub async fn change(&self, address: &Address, key: &Key, method: Method, target: &str, body: Body<'_>) -> Result<Value, Failure> {
        let (content, mime, offset) = match body {
            Body::Nothing => (None, "", None),
            Body::Json(value) => (Some(serde_json::to_vec(value).expect("the body is plain data")), "application/json", None),
            Body::Jpeg(content) => (Some(content), "image/jpeg", None),
            Body::Chunk { offset, content } => (Some(content), "application/octet-stream", Some(offset)),
        };
        let mut request = self.signed(address, key, method, target, content.as_deref()).timeout(Duration::from_secs(1800));
        if let Some(offset) = offset {
            request = request.header("Upload-Offset", offset);
        }
        if let Some(content) = content {
            request = request.header("Content-Type", mime).body(content);
        }
        read_answer(request).await.map_err(|(_, failure)| failure)
    }
}

/// What a request to change something carries.
pub enum Body<'a> {
    Nothing,
    Json(&'a Value),
    Jpeg(Vec<u8>),
    Chunk { offset: u64, content: Vec<u8> },
}

/// Sends a request and returns the hub's answer, or its status and error.
async fn read_answer(request: RequestBuilder) -> Result<Value, (Option<u16>, Failure)> {
    let response = request.send().await.map_err(|error| (None, offline(error)))?;
    let status = response.status();
    let answer: Result<Value, _> = response.json().await;
    match answer {
        Ok(value) if status.is_success() => Ok(value),
        Ok(value) if value["error"].is_string() => Err((Some(status.as_u16()), Failure::new(value["error"].as_str().unwrap_or_default()))),
        Ok(_) => Err((Some(status.as_u16()), Failure::new(Failure::NOT_A_HUB))),
        Err(error) if error.is_decode() => Err((Some(status.as_u16()), Failure::new(Failure::NOT_A_HUB))),
        Err(error) => Err((None, offline(error))),
    }
}

fn offline(_: reqwest::Error) -> Failure {
    Failure::new(Failure::OFFLINE)
}

fn now() -> i64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |time| time.as_secs() as i64)
}

/// 32 random bytes as 43 characters of base64url.
fn random_secret() -> String {
    base64::prelude::BASE64_URL_SAFE_NO_PAD.encode(crate::keys::random::<32>())
}

/// Accepts what people type, such as `lanbox.local:8080`, and returns `http://lanbox.local:8080`.
fn parse_origin(text: &str) -> Result<String, Failure> {
    let invalid = || Failure::new(Failure::INVALID_ADDRESS);
    let text = text.trim();
    let text = if text.contains("://") { text.to_owned() } else { format!("http://{text}") };
    let url = Url::parse(&text).map_err(|_| invalid())?;
    let plain =
        url.username().is_empty() && url.password().is_none() && url.path() == "/" && url.query().is_none() && url.fragment().is_none();
    // Hubs are only on the LAN, where nobody can issue certificates.
    if url.scheme() != "http" || url.host_str().is_none_or(str::is_empty) || !plain {
        return Err(invalid());
    }
    Ok(url.origin().ascii_serialization())
}

/// Creates the Authorization header for one request.
fn authorize(key: &Key, method: &str, url: &str, body: Option<&[u8]>, created_at: i64) -> String {
    // The nonce keeps equal requests in the same second apart; the hub accepts each event once.
    let nonce = hex(&crate::keys::random::<16>());
    let mut tags =
        vec![vec!["u".to_owned(), url.to_owned()], vec!["method".to_owned(), method.to_owned()], vec!["nonce".to_owned(), nonce]];
    if let Some(body) = body {
        tags.push(vec!["payload".to_owned(), hex(&Sha256::digest(body))]);
    }
    let pubkey = key.public_hex();
    let content = json!([0, pubkey, created_at, 27235, tags, ""]).to_string();
    let id: [u8; 32] = Sha256::digest(content).into();
    let event = json!({
        "id": hex(&id),
        "pubkey": pubkey,
        "created_at": created_at,
        "kind": 27235,
        "tags": tags,
        "content": "",
        "sig": key.sign(&id),
    });
    format!("Nostr {}", BASE64_STANDARD.encode(event.to_string()))
}

/// Reads the date format that every web server sends, such as `Sun, 27 Dec 2026 16:35:46 GMT`.
fn parse_http_date(text: &str) -> Option<i64> {
    const MONTHS: [&str; 12] = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
    let parts: Vec<&str> = text.split([' ', ':']).collect();
    let [_, day, month, year, hour, minute, second, "GMT"] = parts[..] else { return None };
    let month = MONTHS.iter().position(|name| *name == month)? as i64 + 1;
    let number = |text: &str| text.parse::<i64>().ok();
    let (year, day) = (number(year)?, number(day)?);
    // Days since 1970, counting years from March so that leap days come last.
    let (shifted_year, shifted_month) = if month > 2 { (year, month - 3) } else { (year - 1, month + 9) };
    let days =
        shifted_year * 365 + shifted_year / 4 - shifted_year / 100 + shifted_year / 400 + (shifted_month * 153 + 2) / 5 + day - 1 - 719_468;
    Some(((days * 24 + number(hour)?) * 60 + number(minute)?) * 60 + number(second)?)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn accepts_addresses_people_type() {
        for (text, want) in [
            ("lanbox.local", Some("http://lanbox.local")),
            ("lanbox.local:80", Some("http://lanbox.local")),
            ("lanbox.local:8080", Some("http://lanbox.local:8080")),
            (" http://LANBOX.local:8080/ ", Some("http://lanbox.local:8080")),
            ("192.168.1.10:80", Some("http://192.168.1.10")),
            ("https://hub.example", None),
            ("ftp://hub.example", None),
            ("lanbox.local:8080/api", None),
            ("http://me@lanbox.local", None),
            ("lanbox.local?x", None),
            ("two words", None),
            ("", None),
        ] {
            assert_eq!(parse_origin(text).ok().as_deref(), want, "{text}");
        }
    }

    #[test]
    fn reads_http_dates() {
        for (text, want) in [
            ("Thu, 01 Jan 1970 00:00:00 GMT", Some(0)),
            ("Fri, 15 Jan 2027 08:00:00 GMT", Some(1_800_000_000)),
            ("Thu, 29 Feb 2024 23:59:59 GMT", Some(1_709_251_199)),
            ("Sun, 01 Mar 2026 00:00:00 GMT", Some(1_772_323_200)),
            ("yesterday", None),
            ("Fri, 15 Foo 2027 08:00:00 GMT", None),
        ] {
            assert_eq!(parse_http_date(text), want, "{text}");
        }
    }

    #[test]
    fn signs_exactly_the_request() {
        let key = Key::generate();
        let header = authorize(&key, "POST", "http://lanbox.local:8080/a?q=%C3%A4&x=\"", Some(b"{}"), 1_800_000_000);
        let event: Value = serde_json::from_slice(&BASE64_STANDARD.decode(header.strip_prefix("Nostr ").unwrap()).unwrap()).unwrap();
        let nonce = event["tags"][2][1].as_str().unwrap();
        assert_eq!(nonce.len(), 32);
        assert_eq!(
            event["tags"],
            json!([
                ["u", "http://lanbox.local:8080/a?q=%C3%A4&x=\""],
                ["method", "POST"],
                ["nonce", nonce],
                ["payload", "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"],
            ])
        );
        let serialized = format!(
            r#"[0,"{}",1800000000,27235,[["u","http://lanbox.local:8080/a?q=%C3%A4&x=\""],["method","POST"],["nonce","{nonce}"],["payload","44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"]],""]"#,
            key.public_hex()
        );
        assert_eq!(event["id"], hex(&Sha256::digest(serialized)));
        assert!(!authorize(&key, "GET", "http://x", None, 0).is_empty());
    }
}
