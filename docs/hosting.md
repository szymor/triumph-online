# Hosting a server

Anyone can run a server for Triumph Online. It is one program that needs nothing else, not even a database. Players choose
your server in the game, under Options, Server.

## At home, for friends

1. Download the server for your system from the [releases](https://github.com/szymor/triumph-online/releases) and unpack it.
2. Start `triumph-server`, or `triumph-server.exe` on Windows. It listens on TCP port 2099.
3. Players in your home network enter the address of your computer, such as `192.168.1.5`.
4. For players elsewhere, forward TCP port 2099 in your router to your computer. They enter your address on the internet
   with the port, such as `203.0.113.7:2099`.

The port may be left out. The game then uses 2099 for an address made of numbers. For a name on the internet, it first tries
an encrypted connection on port 443, and then one without encryption on port 2099. With `wss://` in front of the name, it
only accepts an encrypted one.

Players can also open `http://192.168.1.5:2099` in a browser and play there, without a download. The browser version has no
music. It needs a keyboard or a gamepad, and a browser with WebGL 2, such as a current Chrome, Edge or Firefox.

This connection is not encrypted, so others in the same network could read the chat.

## On a Linux server, for everyone

You need a server with systemd, a name that leads to it (such as `play.example.org`), and TCP port 443 open and unused.
A small one is enough: 512 MB of memory and one processor. Each player receives about 6 kB per second, and the browser
version is a download of 11 MB, which browsers keep.

1. Unpack the download on the server. Use `arm64` instead of `amd64` for ARM processors.

   ```bash
   tar xf triumph-online-server-*-linux-amd64.tar.gz && cd triumph-online-server-*-linux-amd64
   ```

2. Install the program, its settings and the service.

   ```bash
   sudo install -m 755 triumph-server /usr/local/bin/
   sudo install -D -m 644 server.conf /etc/triumph-online/server.conf
   sudo install -m 644 triumph-online.service /etc/systemd/system/
   ```

3. Open `/etc/triumph-online/server.conf` in an editor, remove the `#` in front of `domain` and enter your name. With this
   you accept the [terms of Let's Encrypt](https://letsencrypt.org/repository/), which gives your server a free certificate.
   The server gets and renews it by itself.

4. Start the server, now and whenever the computer starts.

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable --now triumph-online
   ```

5. Check it. The first answer can take some seconds, because the certificate is made then.

   ```bash
   curl https://play.example.org/status
   ```

   It should answer with something like `{"version":"684605f","protocol":6,"players":0,"rooms":0}`.

Players enter only the name, `play.example.org`, or open `https://play.example.org` in a browser.

### Behind nginx

If nginx already uses port 443, let it do the encryption. In `server.conf`, leave out `domain` and set:

```
addr = 127.0.0.1:2099
behind-proxy = true
```

Add this to the nginx site that has your name and its certificate:

```nginx
location / {
    proxy_pass http://127.0.0.1:2099;
}
location = /play {
    proxy_pass http://127.0.0.1:2099;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_buffering off;
}
```

The first part is only for the browser version, which can also have a folder of its own: use `location /triumph/`, and
`http://127.0.0.1:2099/` with a slash at its end. Then `/triumph/play` needs the second part as well, and leads to
`http://127.0.0.1:2099/play`.

Never use `behind-proxy` without a proxy: players could then pretend to have any address.

## Settings

Every setting can be a line in the file, a flag (`-rooms 20`) or an environment variable (`TRIUMPH_ROOMS=20`). Flags win over
variables, and variables win over the file.

| Setting | Meaning | Without it |
|---|---|---|
| `addr` | Address and port to listen on | `:443` with encryption, `:2099` without |
| `domain` | Name of the server, for a certificate from Let's Encrypt | no encryption |
| `cert-dir` | Folder for these certificates | `certificates` |
| `acme` | Address of another certificate service, such as the [test service](https://letsencrypt.org/docs/staging-environment/) of Let's Encrypt | Let's Encrypt |
| `cert`, `key` | Files with a certificate of your own, instead of `domain` | |
| `players` | Most players at one time | 200 |
| `per-address` | Most players from one network address | 8 |
| `rooms` | Most rooms at one time | 50 |
| `behind-proxy` | Take the players' addresses from `X-Forwarded-For` | false |

`-config` names the file, and `-version` prints the version, which is a commit of this repository.

## Updates

A game and a server work together if they have the same protocol number, which the release notes mention. The game tells
players when a server has a newer version. Update the server by replacing the program:

```bash
sudo install -m 755 triumph-server /usr/local/bin/ && sudo systemctl restart triumph-online
```

A restart ends all running games.

## Problems

- **See what the server says:** `journalctl -u triumph-online -e`. It never records names or chat, but failed
  connections can show addresses.
- **"no answer" in the game:** the port is closed, or it is not the usual one and is missing in the address. Check the
  firewall of the server, and the one of your hosting company.
- **No certificate:** the name has to lead to this server, also over IPv6 if it has an AAAA record. Let's Encrypt has to reach
  port 443.
- **"This server was built without the browser version":** you built it yourself. Run `scripts/web.sh` before `go build`.
- **"wrong version" in the game:** update the server or the game.
