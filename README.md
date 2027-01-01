# yearbook

**Your year in code, card by card. Private until you approve.**

For any year, not just this one: your Git history, a list of your posts and a few lines in your own words become one page.

yearbook reads your local git history (read-only) and a list of your public posts.
It proposes one card per month, one per Git tag, one per post, and a "busiest weeks" chart.
Every card starts **private**. A scrubber removes secrets, e-mail and IP addresses, computer
names, home folder paths and people's names before you see anything. You approve cards one by one
on a local page (127.0.0.1); there is no approve command, so nothing is approved unseen. The export is one static `index.html` with the
approved cards only. It works offline and reads well on a phone. Nothing is uploaded, and yearbook
never publishes anything.

Made for the DEV New Year Challenge 2026, prompt "Build Your 2026 Archive".

## A year in twelve tiles

The page shown here is a real example, the author's own 2026.

![The twelve-card 2026 archive in light appearance](docs/archive-2026/page-light-1440.png)

A year of building bashy: twelve selected cards from public project history, posts and personal reflections. The picture was captured in a 1440-pixel-wide Chrome viewport. [Download the one-file archive](docs/archive-2026/index.html); GitHub displays its source rather than hosting it as a live page.

## Local review

![Yearbook review screen with fictional sample data, phone width dark](docs/screenshots/review-390-dark.png)

Yearbook review screen with fictional sample data.

The current export is a numbered tile wall with a visible card count, light/dark colours and a one-column narrow layout. Opening and highlight come first, dated cards keep chronological order, a full-year chart follows, and next year comes last. It preserves public words and links, wraps long text, and prints without relying on colour. Internal card IDs and non-month aggregate stats are not published. The local review screen is unchanged.

## Start a private sample with one command

With the yearbook executable on your PATH, run:

```sh
yearbook demo
```

This creates a fresh directory in your operating system’s temporary folder,
writes a small explicit three-card 2026 fixture, and prints a local review URL.
Two cards are ordinary and one is held for a planted fake secret. Git is not
needed for this command. This is distinct from the Git-generated 21-card sample
with more cards.
No repository path, Git, Bashy installation or real data is needed. Every card starts
private; approving cards is your job. It does not approve or export anything.
Open the printed URL and stop review with Ctrl-C. The printed sample directory
is retained; delete it only when review and all other readers are finished.
The review server chooses an available loopback port.

Clicks tested in Chrome. Safari not tested.

From a source checkout, build with `go build -o yearbook .`, then run
`./yearbook demo` (PowerShell: `go build -o yearbook.exe .`, then
`.\yearbook.exe demo`). Building requires Go 1.22 or newer.

## Downloads

Choose a program from [Yearbook v1.0.0](https://github.com/dhnt/yearbook/releases/tag/v1.0.0).
The programs are unsigned; macOS and Windows may warn about or block a browser
download. The checks below do not establish warning-free browser downloads.
Before running a program, compare its SHA-256 with the matching platform filename in
[SHA256SUMS](https://github.com/dhnt/yearbook/releases/download/v1.0.0/SHA256SUMS).
A matching checksum checks the downloaded bytes; it is not a publisher signature.

Choose the command matching your operating system and processor:

macOS, Apple silicon:

```sh
curl -fsSLo yearbook https://github.com/dhnt/yearbook/releases/download/v1.0.0/yearbook-darwin-arm64
```

macOS, Intel:

```sh
curl -fsSLo yearbook https://github.com/dhnt/yearbook/releases/download/v1.0.0/yearbook-darwin-amd64
```

Linux, x86-64:

```sh
curl -fsSLo yearbook https://github.com/dhnt/yearbook/releases/download/v1.0.0/yearbook-linux-amd64
```

Linux, ARM64 (built, not run):

```sh
curl -fsSLo yearbook https://github.com/dhnt/yearbook/releases/download/v1.0.0/yearbook-linux-arm64
```

Windows, x86-64 (PowerShell):

```powershell
curl.exe -fsSLo yearbook.exe https://github.com/dhnt/yearbook/releases/download/v1.0.0/yearbook-windows-amd64.exe
```

Windows, ARM64 (PowerShell; built, not run):

```powershell
curl.exe -fsSLo yearbook.exe https://github.com/dhnt/yearbook/releases/download/v1.0.0/yearbook-windows-arm64.exe
```

After a successful download, print its SHA-256: `shasum -a 256 yearbook` on
macOS, `sha256sum yearbook` on Linux, or `Get-FileHash .\yearbook.exe -Algorithm SHA256`
in PowerShell. Compare it with the line for your selected platform in SHA256SUMS
(the downloaded file is renamed to `yearbook` or `yearbook.exe`). If it differs,
do not run the file. After it matches, run `chmod +x yearbook && ./yearbook demo`
on macOS/Linux, or `.\yearbook.exe demo` in PowerShell.

Checked before the release, on the same files:

| Platform | Staged result |
|---|---|
| macOS ARM64 | passed on two Macs |
| macOS x86-64 | passed through Rosetta; no physical Intel Mac tested |
| Linux x86-64 | passed on Ubuntu 24.04 as an ordinary user |
| Windows x86-64 | passed on Windows 11 without Git installed |
| Linux ARM64 | built, not tested |
| Windows ARM64 | built, not tested |

The checks covered the three-card no-Git demo, local page response, sample
label, private state, no automatic export, loopback binding and interrupt
retention. They did not establish public-download behavior or a person's visual
review of the page on Windows or Linux. Local automated page checks are not a
physical-phone test.

## Try it step by step (made-up data)

You need `git` for the full sample and collection of repository history, and
Go 1.22 or newer to build from source. `yearbook demo` needs neither Git nor
Go when using an already built executable.

```sh
# Run after the intended repository is published
git clone https://github.com/dhnt/yearbook yearbook && cd yearbook
go build -o yearbook .
./yearbook sample --out /tmp/yb-demo --year 2026
./yearbook collect --repo /tmp/yb-demo/pocket-ledger --repo /tmp/yb-demo/trail-notes \
  --repo /tmp/yb-demo/garden-bot --posts /tmp/yb-demo/posts.json --year 2026 --state /tmp/yb-demo/state.json
./yearbook review --state /tmp/yb-demo/state.json
```

Open the address it prints (http://127.0.0.1:8426). At the top, write a short opening, one highlight
and one line for 2027 if you like; they are cards too and start private. Approve a few cards. One
card is **held**: its "what broke" line had an AWS key in it, so you cannot approve it. Then:

```sh
./yearbook status --state /tmp/yb-demo/state.json          # what is private, approved, flagged, held
./yearbook export --state /tmp/yb-demo/state.json --out /tmp/yb-demo/site
open /tmp/yb-demo/site/index.html      # or xdg-open on Linux
```

The sample data is made up: three small projects and four posts by a made-up person. A few commits
contain planted problems (a fake key, a home path, a computer name, an e-mail address) so you can
watch the scrubber work.

## Your own year

```sh
./yearbook collect --repo ~/code/app-one --repo ~/code/app-two --posts posts.json \
  --private-words ~/.yearbook/private-words.txt --year 2026 --state ~/.yearbook/2026.json
./yearbook review --state ~/.yearbook/2026.json
./yearbook private --state ~/.yearbook/2026.json --card m-2026-03   # take back an approval
./yearbook export --state ~/.yearbook/2026.json --out ~/yearbook-site
```

`posts.json` is a list you write yourself: `[{"title": "...", "url": "https://...", "date": "2026-05-02", "summary": "..."}]`.

`private-words.txt` is yours too: one word or phrase per line, `#` for comments. Put in your customers,
projects and colleagues. A card that mentions one is held. Later runs keep the list if you leave the flag out.

## What stays private

| Rule | How |
|---|---|
| Every card starts private | `collect` never approves. A card you approved goes back to private if its text changes. |
| Secrets hold a card | Keys, tokens, `password=`, `access_token=`, private keys, JWTs, long random strings, and any `word: value` or `word is value` in any language whose value looks random (`Passwort: Zx9E2EPw1`, `my password is Zx9E2EPw1`). Text is also checked decoded (percent, base64, hex) and with split words joined (`pass word =`). The text is removed and the card cannot be approved. |
| Your private words hold a card | Words or phrases from `--private-words`, without regard to accents, capitals, or the separator between the words of a phrase (`Globex Corporation`, `Globex-Corporation`, `GlobexCorporation` all match). |
| Flagged for you to read | Ticket numbers (`ABC-1234`, also lowercase or without the dash) and secret-looking file or variable names (`prod-secrets.env`, `id_rsa`, also bare like `prod-secrets` or `idrsa`). |
| Other private things are removed | e-mail and IP addresses, `*.local` names and your computer's name, `/Users/…`, `/home/…`, `C:\Users\…` and `~/…` paths, git author names (also without accents, and short parts like `Wei`) and your login name. |
| Links | Only plain public `https://` links without a query string, without a token in the path, and with no fragment other than a plain anchor. Anything else is dropped. |
| What you saw is what you approve | Each Approve button carries the card's hash. If `collect` changed the card meanwhile, the approval is refused. |
| Export checks again | Approved cards are scrubbed a second time. Any finding or edit leaves the card out, and `export` exits 1. |
| Your git repositories | Read only, with `git log` and `git for-each-ref`. Nothing is written into them. |
| The state file | Stays on your computer with mode 0600. It is never part of the page. |

**The scrubber is a help, not a proof.** It cannot read your mind, so you read and approve every card
yourself, one by one; nothing is ever exported unseen. Known limits: it does not know your customers',
projects' or colleagues' names unless you list them; it misses a short or word-like password after a
keyword (`Passwort: sommer`); it misses a value that is only digits, however long (`code: 48291637`),
because digits alone do not look random enough; and it misses secrets in an encoding other than the three
above, or anything in a picture. That is why every card starts private and the review page says, above
each Approve button: *This check cannot know your customers' names; read the card.*

**One user, one review at a time.** The review page listens on 127.0.0.1 with a random token made when
`review` starts; it stays valid until you stop it. Any program running as you on the same computer can
open the page. yearbook is made for a computer with one user. Only one `review` can run on a given state
file at a time; a second one refuses and says how to go on (stop the other one, or remove its lock file).

The full contract is in [CONTRACT.md](CONTRACT.md).

## Every month, with bashy

```sh
bashy schedule add --name yearbook --cron "0 9 1 * *" -- bashy yearbook collect --repo ~/code/app-one --posts ~/.yearbook/posts.json --year 2026 --state ~/.yearbook/2026.json
```

On the 1st of each month it collects the new commits and posts. Cards you approved stay approved
if they did not change, and new cards start private. The run never approves and never exports.
**It waits for your approval.**

To use yearbook as a bashy command and agent skill, run `./register.sh` once (it needs
[bashy](https://github.com/dhnt/bashy)). The skill tells agents that approving cards is your job. Without bashy, run the same
`collect` line from cron or launchd with `./yearbook` in place of `bashy yearbook`.

## Tests

```sh
go test ./...
```

The tests plant seven made-up secrets in each of eight input fields: commit subjects, repository
name, tag name and message, and post title, link and summary. None of them may reach a card or the
page. Other tests cover encoded, split and foreign-language secrets, links, names without accents,
your private words, the review page (127.0.0.1 only, Host and Origin checks, token, POST only,
approval bound to the shown card), edited state files and read-only git.

## Credits

- Built on [bashy](https://github.com/dhnt/bashy), an existing open-source agentic shell (its
  `schedule` and skill-script parts). yearbook itself is new code, started on 30 December 2026.
- Go standard library only. No network, no fonts or scripts from other sites.
- Written with AI coding agents: Claude models built it; agents on Meta Muse and GLM models
  reviewed it in three rounds, and each finding became a test before the fix.

License: MIT (see LICENSE).
