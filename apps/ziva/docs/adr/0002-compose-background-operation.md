# Use Docker Compose for background operation

Support background
operation through Docker Compose first, deferring native launchd and systemd
services. A shared packaging and operation workflow across macOS and Linux is
worth depending on a container runtime. Linux should start after reboot; on
macOS, starting Docker Desktop after user login is an accepted exception to
startup without login.
