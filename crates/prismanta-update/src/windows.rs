use super::{
    Product, Release, Version,
    archive::{APP, FILES},
    location,
};
use anyhow::{Context, Result, ensure};
use std::{env, fs, io, path::Path, process::Command, thread, time::Duration};

const PREVIOUS: &str = ".prismanta-previous";
const READY: &str = "started";

fn replace(dir: &Path, stage: &Path, app: &str, start: impl FnOnce() -> Result<()>) -> Result<()> {
    ensure!(
        !FILES
            .iter()
            .any(|f| *f != APP && f.eq_ignore_ascii_case(app))
    );
    let previous = dir.join(PREVIOUS);
    fs::create_dir(&previous).context("Previous update has not finished")?;
    let mut moved = Vec::new();
    let mut installed = Vec::new();
    let operation = (|| {
        for &source in FILES {
            let name = if source == APP { app } else { source };
            let path = dir.join(name);
            if path.try_exists()? {
                ensure!(path.symlink_metadata()?.is_file(), "Expected file");
                fs::rename(&path, previous.join(name))?;
                moved.push(name);
            }
            fs::rename(stage.join(source), &path)?;
            installed.push((name, source));
        }
        start()
    })();
    if operation.is_err() {
        // Keep any originals we cannot restore for manual recovery.
        for (name, source) in installed.into_iter().rev() {
            let _ = fs::rename(dir.join(name), stage.join(source));
        }
        let mut restored = true;
        for name in moved.into_iter().rev() {
            if fs::rename(previous.join(name), dir.join(name)).is_err() {
                restored = false;
            }
        }
        if restored {
            let _ = fs::remove_dir(&previous);
        }
        ensure!(restored, "Restore the files in {PREVIOUS} before retrying");
    }
    operation
}

fn start_and_wait(command: &mut Command, previous: &Path) -> Result<()> {
    let mut child = command.spawn()?;
    for _ in 0..450 {
        if child.try_wait()?.is_some() {
            anyhow::bail!("Updated Studio exited during startup");
        }
        if previous.join(READY).is_file() {
            return Ok(());
        }
        thread::sleep(Duration::from_millis(100));
    }
    let _ = child.kill();
    let _ = child.wait();
    anyhow::bail!("Updated Studio did not open")
}

/// Runs on a worker thread while the old window prevents new transfers.
/// Windows permits renaming the mapped executable but defers deleting it until exit.
pub fn install_studio(release: &Release, current: &str) -> Result<()> {
    ensure!(
        cfg!(all(windows, target_arch = "x86_64")) && !cfg!(debug_assertions),
        "Portable release builds only"
    );
    ensure!(release.product == Product::Studio && release.version > Version::parse(current)?);
    let exe = env::current_exe()?;
    let app = exe
        .file_name()
        .and_then(|n| n.to_str())
        .context("Invalid name")?;
    let dir = location()?;
    let stage = tempfile::tempdir_in(&dir)?;
    release.download(stage.path())?;
    replace(&dir, stage.path(), app, || {
        start_and_wait(Command::new(&exe).arg("--updated"), &dir.join(PREVIOUS))
    })
}

fn cleanup(dir: &Path, app: &str) -> io::Result<()> {
    let previous = dir.join(PREVIOUS);
    if !previous.join(READY).is_file() || !previous.symlink_metadata()?.is_dir() {
        return Ok(());
    }
    for &source in FILES {
        let name = if source == APP { app } else { source };
        match fs::remove_file(previous.join(name)) {
            Ok(()) => {}
            Err(e) if e.kind() == io::ErrorKind::NotFound => {}
            Err(e) => return Err(e),
        }
    }
    fs::remove_file(previous.join(READY))?;
    fs::remove_dir(previous)
}

/// Acknowledge only after GPUI has opened the replacement window. Retry cleanup
/// on subsequent starts if Windows was still holding a mapped executable.
pub fn acknowledge_restart() {
    let Ok(exe) = env::current_exe() else { return };
    let Some(dir) = exe.parent() else { return };
    let previous = dir.join(PREVIOUS);
    if !previous.symlink_metadata().is_ok_and(|m| m.is_dir()) {
        return;
    }
    if env::args_os().nth(1).is_some_and(|a| a == "--updated")
        && exe.file_name().is_some_and(|n| previous.join(n).is_file())
    {
        let _ = fs::File::create_new(previous.join(READY));
    }
    if !previous.join(READY).is_file() {
        return;
    }
    thread::spawn(move || {
        let Some(name) = exe.file_name().and_then(|n| n.to_str()) else {
            return;
        };
        for _ in 0..60 {
            thread::sleep(Duration::from_millis(500));
            if cleanup(exe.parent().unwrap(), name).is_ok() {
                break;
            }
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;
    const CUSTOM: &str = "My Studio.exe";

    #[test]
    fn rollback_and_cleanup_only_touch_package_files() -> Result<()> {
        let root = tempfile::tempdir()?;
        let stage = tempfile::tempdir_in(root.path())?;
        let dir = root.path();
        for &file in FILES {
            fs::write(dir.join(if file == APP { CUSTOM } else { file }), b"old")?;
            fs::write(stage.path().join(file), b"new")?;
        }
        fs::write(dir.join("notes.txt"), b"keep")?;
        assert!(
            replace(dir, stage.path(), CUSTOM, || anyhow::bail!(
                "failed startup"
            ))
            .is_err()
        );
        assert_eq!(fs::read(dir.join(CUSTOM))?, b"old");
        assert_eq!(fs::read(dir.join("prismanta_sim.dll"))?, b"old");
        fs::remove_file(stage.path().join("manifest.json"))?;
        assert!(replace(dir, stage.path(), CUSTOM, || panic!()).is_err());
        assert_eq!(fs::read(dir.join(CUSTOM))?, b"old");
        fs::write(stage.path().join("manifest.json"), b"new")?;
        replace(dir, stage.path(), CUSTOM, || Ok(()))?;
        cleanup(dir, CUSTOM)?;
        assert!(dir.join(PREVIOUS).exists());
        fs::write(dir.join(PREVIOUS).join(READY), b"")?;
        cleanup(dir, CUSTOM)?;
        assert!(!dir.join(PREVIOUS).exists());
        assert_eq!(fs::read(dir.join(CUSTOM))?, b"new");
        assert_eq!(fs::read(dir.join("notes.txt"))?, b"keep");
        Ok(())
    }

    #[cfg(windows)]
    #[test]
    fn running_executable_can_be_renamed_and_relaunched() -> Result<()> {
        let exe = env::current_exe()?;
        let dir = exe.parent().unwrap();
        let run = |path: &Path| {
            let mut cmd = Command::new(path);
            cmd.args([
                "--exact",
                "windows::tests::running_executable_can_be_renamed_and_relaunched",
            ]);
            cmd
        };
        if exe.file_name().unwrap() != CUSTOM {
            let root = tempfile::tempdir()?;
            let copy = root.path().join(CUSTOM);
            fs::copy(&exe, &copy)?;
            ensure!(run(&copy).status()?.success());
            let backup = root.path().join(PREVIOUS);
            assert!(backup.join(READY).exists());
            cleanup(root.path(), CUSTOM)?;
            assert!(!backup.exists());
        } else if dir.join(PREVIOUS).is_dir() {
            fs::File::create_new(dir.join(PREVIOUS).join(READY))?;
            thread::sleep(Duration::from_millis(600));
        } else {
            let stage = tempfile::tempdir_in(dir)?;
            for &name in FILES {
                fs::write(stage.path().join(name), b"fixture")?;
            }
            fs::copy(&exe, stage.path().join(APP))?;
            replace(dir, stage.path(), CUSTOM, || {
                start_and_wait(&mut run(&exe), &dir.join(PREVIOUS))
            })?;
            thread::sleep(Duration::from_millis(700));
        }
        Ok(())
    }
}
