//! The entry in the start menu of Linux. Wayland desktops also take the icon of a running program
//! from there, and nothing else creates it, because the client is only unpacked, not installed.

use std::path::{Path, PathBuf};
use std::{env, fs, io};

const ICON: &[u8] = include_bytes!("../icons/128x128@2x.png");

/// Creates or updates the entry. The client works without it, so a failure is only logged.
pub fn update() {
    let home = env::var_os("HOME").map(|home| Path::new(&home).join(".local/share"));
    let data = env::var_os("XDG_DATA_HOME").map(PathBuf::from).filter(|path| path.is_absolute()).or(home);
    let (Some(data), Some(program)) = (data, crate::update::program()) else { return };
    if let Err(error) = write(&data, program) {
        eprintln!("the start menu entry was not written: {error}");
    }
}

fn write(data: &Path, program: &Path) -> io::Result<()> {
    let icon = data.join("miese/icon.png");
    replace(&icon, ICON)?;
    // The desktop finds the entry by its name, which must be the name of the program.
    replace(&data.join("applications/miesegg.desktop"), entry(program, &icon).as_bytes())
}

fn entry(program: &Path, icon: &Path) -> String {
    let mut command = String::new();
    for character in program.display().to_string().chars() {
        match character {
            '"' | '`' | '$' => command.extend(["\\\\", &character.to_string()]),
            '\\' => command.push_str("\\\\\\\\"),
            '%' => command.push_str("%%"),
            _ => command.push(character),
        }
    }
    format!(
        "[Desktop Entry]\nType=Application\nName=miese.gg LAN client\nComment=Games of your LAN party\nExec=\"{command}\"\nIcon={}\nCategories=Game;\nStartupWMClass=miesegg\n",
        icon.display()
    )
}

/// Leaves a file alone that is already right, so that the desktop does not reload its menu.
fn replace(path: &Path, content: &[u8]) -> io::Result<()> {
    if fs::read(path).is_ok_and(|current| current == content) {
        return Ok(());
    }
    fs::create_dir_all(path.parent().expect("the path has a folder"))?;
    fs::write(path, content)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::account::tests::Folder;

    #[test]
    fn writes_an_entry_that_follows_the_program() {
        let folder = Folder::new();
        let file = folder.0.join("applications/miesegg.desktop");
        write(&folder.0, Path::new("/old/miesegg")).unwrap();
        write(&folder.0, Path::new("/new place/100% \"fun\" $x/miesegg")).unwrap();
        let text = fs::read_to_string(&file).unwrap();
        assert!(text.contains("\nExec=\"/new place/100%% \\\\\"fun\\\\\" \\\\$x/miesegg\"\n"), "{text}");
        assert!(text.contains(&format!("\nIcon={}\n", folder.0.join("miese/icon.png").display())), "{text}");
        assert_eq!(fs::read(folder.0.join("miese/icon.png")).unwrap(), ICON);

        let before = fs::metadata(&file).unwrap().modified().unwrap();
        write(&folder.0, Path::new("/new place/100% \"fun\" $x/miesegg")).unwrap();
        assert_eq!(fs::metadata(&file).unwrap().modified().unwrap(), before);
    }
}
