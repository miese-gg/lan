//! Looking up the hub's name. `lanbox.local` has no server that knows it: the hub itself must answer
//! a question to the whole network, and that sometimes gets lost.

use std::collections::HashMap;
use std::io;
use std::net::{SocketAddr, ToSocketAddrs};
use std::sync::{Arc, Mutex, PoisonError};
use std::time::Duration;

use reqwest::dns::{Addrs, Name, Resolve, Resolving};

/// How long a new answer may take if an earlier one is known.
const PATIENCE: Duration = Duration::from_secs(1);

type Lookup = fn(&str) -> io::Result<Vec<SocketAddr>>;

/// Asks the system, and uses the last answer again if there is none.
#[derive(Clone)]
pub struct Names {
    lookup: Lookup,
    known: Arc<Mutex<HashMap<String, Vec<SocketAddr>>>>,
}

impl Names {
    pub fn new() -> Self {
        Self::with(|name| Ok((name, 0).to_socket_addrs()?.collect()))
    }

    fn with(lookup: Lookup) -> Self {
        Self { lookup, known: Arc::default() }
    }

    async fn find(self, name: String) -> io::Result<Vec<SocketAddr>> {
        let known = self.known.lock().unwrap_or_else(PoisonError::into_inner).get(&name).cloned();
        // This goes on after the patience has ended, so that a late answer still helps the next time.
        let mut asking = tokio::task::spawn_blocking(move || {
            let found = (self.lookup)(&name)?;
            if found.is_empty() {
                return Err(io::ErrorKind::NotFound.into());
            }
            self.known.lock().unwrap_or_else(PoisonError::into_inner).insert(name, found.clone());
            Ok(found)
        });
        let Some(known) = known else { return asking.await? };
        match tokio::time::timeout(PATIENCE, &mut asking).await {
            Ok(Ok(Ok(found))) => Ok(found),
            _ => Ok(known),
        }
    }
}

impl Resolve for Names {
    fn resolve(&self, name: Name) -> Resolving {
        let (names, name) = (self.clone(), name.as_str().to_owned());
        Box::pin(async move { Ok(Box::new(names.find(name).await?.into_iter()) as Addrs) })
    }
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicUsize, Ordering};

    use super::*;
    use crate::account::tests::run;

    #[test]
    fn uses_the_last_address_while_the_name_is_not_found() {
        static ASKED: AtomicUsize = AtomicUsize::new(0);
        let address = |last: u8| SocketAddr::from(([10, 0, 0, last], 0));
        let names = Names::with(|_| match ASKED.fetch_add(1, Ordering::SeqCst) {
            1 => Ok(vec![SocketAddr::from(([10, 0, 0, 1], 0))]),
            3 => Ok(Vec::new()),
            4 => {
                std::thread::sleep(PATIENCE * 2);
                Err(io::ErrorKind::TimedOut.into())
            }
            5 => Ok(vec![SocketAddr::from(([10, 0, 0, 2], 0))]),
            _ => Err(io::ErrorKind::NotFound.into()),
        });
        let find = |name: &str| run(names.clone().find(name.to_owned())).ok();
        assert_eq!(find("lanbox.local"), None, "nothing is known yet");
        assert_eq!(find("lanbox.local"), Some(vec![address(1)]));
        for problem in ["not found", "empty", "too slow"] {
            assert_eq!(find("lanbox.local"), Some(vec![address(1)]), "{problem}");
        }
        assert_eq!(find("lanbox.local"), Some(vec![address(2)]), "a new address replaces the old one");
        assert_eq!(find("other.local"), None);
    }
}
