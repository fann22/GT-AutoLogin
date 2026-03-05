package main

import (
    "compress/gzip"
    "context"
    "crypto/tls"
    "fmt"
    "io"
    "log"
    "net"
    "net/http"
    "net/url"
    "os"
    "strings"
    "time"

    "github.com/PuerkitoBio/goquery"
    "golang.ngrok.com/ngrok"
    "golang.ngrok.com/ngrok/config"
)

const (
    growID         = "your_growid"
    password       = "your_password"

    ngrokAuthtoken = "your_ngrok_token"
    addrGrowtopia  = "127.0.0.1:443"
)

var verbose = false
var ngrokUrl = ""

var directResolver = &net.Resolver{
    PreferGo: true,
    Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
        return net.Dial("udp", "8.8.8.8:53")
    },
}

var client = &http.Client{
    Timeout: 15 * time.Second,
    Transport: &http.Transport{
        TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
        DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
            host, port, _ := net.SplitHostPort(addr)
            if host == "login.growtopiagame.com" {
                addrs, err := directResolver.LookupHost(ctx, host)
                if err != nil {
                    return nil, err
                }
                resolved := net.JoinHostPort(addrs[0], port)
                logf("[DNS] login.growtopiagame.com → %s", addrs[0])
                return net.Dial(network, resolved)
            }
            return net.Dial(network, addr)
        },
    },
}

func logf(format string, args ...interface{}) {
    if verbose {
        fmt.Printf(format+"\n", args...)
    }
}

func growtopiaHandler() http.Handler {
    mux := http.NewServeMux()
    mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        bodyBytes, err := io.ReadAll(r.Body)
        if err != nil {
            http.Error(w, "Failed to read body", http.StatusInternalServerError)
            return
        }
        defer r.Body.Close()

        formData, _ := url.ParseQuery(string(bodyBytes))
        logf("[growtopia1] %s %s | params: %v", r.Method, r.URL.Path, formData)

        targetURL := "https://www.growtopia2.com" + r.URL.RequestURI()
        req, err := http.NewRequest(r.Method, targetURL, strings.NewReader(formData.Encode()))
        if err != nil {
            http.Error(w, "Failed to create request", http.StatusInternalServerError)
            return
        }

        for key, values := range r.Header {
            for _, v := range values {
                req.Header.Add(key, v)
            }
        }
        req.Header.Set("Host", "www.growtopia2.com")

        resp, err := client.Do(req)
        if err != nil {
            logf("[growtopia1] forward error: %v", err)
            http.Error(w, "Failed to forward", http.StatusBadGateway)
            return
        }
        defer resp.Body.Close()

        respBytes, _ := io.ReadAll(resp.Body)

        if r.URL.Path == "/growtopia/server_data.php" {
            var sb strings.Builder
            for _, line := range strings.Split(string(respBytes), "\n") {
                if line == "" {
                    continue
                }
                if parts := strings.SplitN(line, "|", 2); parts[0] == "loginurl" {
                    line = "loginurl|" + ngrokUrl
                }
                sb.WriteString(line + "\n")
            }
            respBytes = []byte(strings.TrimSpace(sb.String()))
        }

        logf("[growtopia1] response [%d]: %s", resp.StatusCode, respBytes)

        for key, values := range resp.Header {
            for _, v := range values {
                w.Header().Add(key, v)
            }
        }
        w.Header().Del("Content-Length")
        w.WriteHeader(resp.StatusCode)
        w.Write(respBytes)
    })
    return mux
}

func loginHandler() http.Handler {
    mux := http.NewServeMux()
    mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        logf("[login] %s %s %s", r.Method, r.URL.Path, r.Proto)
        for key, values := range r.Header {
            logf("[login] header %s: %s", key, strings.Join(values, ", "))
        }

        bodyBytes, _ := io.ReadAll(r.Body)
        defer r.Body.Close()
        logf("[login] body: %s", bodyBytes)

        targetURL := "https://login.growtopiagame.com" + r.URL.RequestURI()
        req, err := http.NewRequest(r.Method, targetURL, strings.NewReader(string(bodyBytes)))
        if err != nil {
            http.Error(w, "Failed to create request", http.StatusInternalServerError)
            return
        }

        for key, values := range r.Header {
            for _, v := range values {
                req.Header.Add(key, v)
            }
        }
        req.Header.Set("Host", "login.growtopiagame.com")

        resp, err := client.Do(req)
        if err != nil {
            logf("[login] forward error: %v", err)
            http.Error(w, "Failed to forward", http.StatusBadGateway)
            return
        }
        defer resp.Body.Close()

        var respReader io.Reader = resp.Body
        if resp.Header.Get("Content-Encoding") == "gzip" {
            gz, err := gzip.NewReader(resp.Body)
            if err != nil {
                logf("[login] gzip error: %v", err)
            } else {
                defer gz.Close()
                respReader = gz
            }
        }

        respBytes, _ := io.ReadAll(respReader)
        respBytes = []byte(strings.ReplaceAll(string(respBytes), "login.growtopiagame.com", ngrokUrl))

        if r.URL.Path == "/player/login/dashboard" {
            url, exists := "", false
            doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(respBytes)))
            if err != nil {
                logf("[login] goquery error: %v", err)
                goto skip0
            }
            url, exists = doc.Find("#or").Closest(".row").Next().Find("a.grow-login").Attr("href")
            if exists {
                logf("[login] redirecting to: %s", url)
                http.Redirect(w, r, url, http.StatusFound)
                return
            }
        skip0:
        }

        if r.URL.Path == "/player/growid/login" {
            doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(respBytes)))
            if err != nil {
                logf("[login] goquery error: %v", err)
                goto write
            }
            if token, ok := doc.Find("input[name='_token']").Attr("value"); ok {
                content, err := os.ReadFile("assets/login_page.html")
                if err != nil {
                    logf("[login] read login_page.html error: %v", err)
                    goto write
                }
                page := string(content)
                page = strings.ReplaceAll(page, "GROWID_PLACEHOLDER", growID)
                page = strings.ReplaceAll(page, "PASSWORD_PLACEHOLDER", password)
                page = strings.ReplaceAll(page, "TOKEN_PLACEHOLDER", token)
                respBytes = []byte(page)
            } else {
                logf("[login] _token not found")
            }
        }

    write:
        logf("[login] response [%d]: %s", resp.StatusCode, respBytes)

        for key, values := range resp.Header {
            for _, v := range values {
                w.Header().Add(key, v)
            }
        }
        w.Header().Del("Content-Encoding")
        w.Header().Del("Content-Length")
        w.WriteHeader(resp.StatusCode)
        w.Write(respBytes)
    })
    return mux
}

func tlsConfigFor(cert tls.Certificate) *tls.Config {
    return &tls.Config{Certificates: []tls.Certificate{cert}}
}

func main() {
    for _, arg := range os.Args[1:] {
        if arg == "-v" || arg == "--verbose" {
            verbose = true
        }
    }

    growtopia1Cert, err := tls.LoadX509KeyPair("assets/growtopia1.pem", "assets/growtopia1.key")
    if err != nil {
        log.Fatalf("Failed to load cert: %v", err)
    }

    serverGrowtopia := &http.Server{
        Addr:      addrGrowtopia,
        Handler:   growtopiaHandler(),
        TLSConfig: tlsConfigFor(growtopia1Cert),
        ErrorLog:  log.New(io.Discard, "", 0),
    }

    serverLogin := &http.Server{
        Handler:  loginHandler(),
        ErrorLog: log.New(io.Discard, "", 0),
    }

    fmt.Println("=== Growtopia MITM Proxy ===")

    tun, err := ngrok.Listen(context.Background(),
        config.HTTPEndpoint(),
        ngrok.WithAuthtoken(ngrokAuthtoken),
    )
    if err != nil {
        log.Fatalf("[ngrok] failed: %v", err)
    }
    ngrokUrl = strings.Split(tun.URL(), "://")[1]

    fmt.Printf("[.1] growtopia1.com → %s\n", addrGrowtopia)
    fmt.Printf("[.2] login server   → %s\n", tun.URL())

    go func() {
        ln, err := net.Listen("tcp", addrGrowtopia)
        if err != nil {
            log.Fatalf("[.1] listen error: %v", err)
        }
        tlsLn := tls.NewListener(ln, tlsConfigFor(growtopia1Cert))
        if err := serverGrowtopia.Serve(tlsLn); err != nil {
            log.Fatalf("[.1] server error: %v", err)
        }
    }()

    fmt.Println("[.2] login server running via ngrok...")
    if err := serverLogin.Serve(tun); err != nil {
        log.Fatalf("[.2] server error: %v", err)
    }
}