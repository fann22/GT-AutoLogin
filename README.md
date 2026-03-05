# Growtopia MITM Proxy

A man-in-the-middle proxy for Growtopia that intercepts login traffic and injects a custom login page with saved credentials.

## Motivation

Growtopia's login session is badly designed. When the server is overloaded — which happens often — your session gets dropped and you're forced to re-enter your GrowID and password every single time you try to reconnect. This tool automates that process so you don't have to.

## Limitations

- **Legacy accounts only.** Apple ID and Google login are not supported and likely never will be. The OAuth flow those methods use is significantly harder to intercept.

## How It Works

- Intercepts traffic from `growtopia1.com` and `login.growtopiagame.com`
- Replaces the `loginurl` in `server_data.php` with the ngrok tunnel URL
- Serves a custom login page with hardcoded credentials and auto-submits the form

## Prerequisites

- Rooted device `(for Android users)`
- [Go](https://golang.org/dl/) 1.21+
- [ngrok account](https://dashboard.ngrok.com/) with an authtoken
- The following entries in your system `hosts` file:
  ```
  127.0.0.1 growtopia1.com www.growtopia1.com
  ```

## Project Structure

```
.
├── main.go
└── assets/
    ├── growtopia1.pem
    ├── growtopia1.key
    └── login_page.html
```

## Build

```bash
go mod tidy
go build -o mitm .
```

## Configuration

Before building, edit the constants in `main.go`:

| Constant | Description |
|---|---|
| `growID` | Your Growtopia username |
| `password` | Your Growtopia password |
| `ngrokAuthtoken` | Your ngrok authtoken |

## Usage

```bash
# Run normally
./mitm

# Run with verbose logging
./mitm -v
./mitm --verbose

# For Android users, use this tool with "su -c" as follow:
su -c ./mitm
```

When started, the proxy will print the listening addresses:

```
=== Growtopia MITM Proxy ===
[.1] growtopia1.com → 127.0.0.1:443
[.2] login server   → https://xxxx-xxxx.ngrok-free.app
```

## License

This project is licensed under the GNU General Public License v3.0. See [LICENSE](LICENSE) for details.
