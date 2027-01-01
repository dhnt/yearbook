# yearbook contract (schema `yearbook-1`)

A year in review from your own local git history and a list of your public posts.
Every card starts **private**. Nothing leaves your computer. Only cards you approve,
one by one, go into the exported page.

## Commands

| Command | Reads | Writes | Network |
|---|---|---|---|
| `yearbook sample --out DIR` | nothing | made-up repositories and `posts.json` in DIR | none |
| `yearbook collect --repo DIR [--repo DIR...] [--posts FILE] [--private-words FILE] --year YYYY --state FILE` | git history (read-only), the posts file, your private words file | the state file (mode 0600) | none |
| `yearbook review --state FILE [--addr 127.0.0.1:PORT]` | the state file | the state file, on your click; a lock file next to it while it runs | listens on 127.0.0.1 only |
| `yearbook private --state FILE --card ID` | the state file | the state file | none |

There is no `approve` command: a card is approved only on the review page, by a person who saw it.
| `yearbook export --state FILE --out DIR` | the state file | `DIR/index.html` (approved cards only) | none |
| `yearbook status --state FILE [--json]` | the state file | nothing | none |

Exit codes: 0 done; 1 a check failed (for example: export found a card it refused); 2 wrong use.

## Reading git (read-only)
- `git --no-optional-locks -C DIR log --all --no-merges --since --until`, and `git for-each-ref refs/tags`. No other git command. Nothing is written into the repository.
- Author names and e-mail addresses are never copied into a card. They are added to the scrubber's list of names to remove.
- The repository's folder name is shown only after scrubbing; the full path is never stored in a card.

## Cards
```
{ "id": "m-2026-03" | "p-<sha>" | "t-<sha>" | "chart" | "w-intro" | "w-highlight" | "w-next",
  "kind": "month" | "post" | "milestone" | "chart" | "intro" | "highlight" | "next",
  "month": "2026-03", "title": "...", "body": ["..."], "broke": ["fix lines: what broke, what I learned"],
  "url": "https://..." | "", "weeks": [53 weekly commit counts, chart only],
  "stats": {"commits": 12, "fixes": 3, "projects": 2},
  "status": "private" | "approved",
  "flags": [{"field": "title", "kind": "secret", "note": "AWS access key removed"}],
  "hold": true | false,
  "hash": "sha256 of the card's public fields" }
```
- `collect` always writes new cards as `private`. A card that was approved before stays approved only if its `hash` is unchanged; any change makes it `private` again.
- `hold: true` means the card **cannot be approved**. It is set when the scrubber found a secret, or could not be sure (fail closed).
- Your own words: `intro` (a short personal opening, at most 400 characters), `highlight` (one highlight, at most 300) and `next` (one line for 2027, at most 140) are written by you on the review page. They are cards like the others: scrubbed, private until you approve them, kept by `collect`.
- The state file also holds `private_words` (names to remove) and `private_list` (your words that hold a card). Neither is ever exported.

## Scrubber (runs on every public field: title, every body line, url, month, ids)
Each field is checked as written **and** decoded: percent-encoding, base64 and hex runs are decoded (two levels), and
words split by spaces are joined (`pass word =`, `AKIA 1234 …`). A secret found only in a decoded or joined form
replaces the whole field with `[secret removed]` and holds the card.
| Kind | Examples | Action |
|---|---|---|
| secret | AWS/GitHub/Slack/OpenAI-style keys, private key blocks, `password=`, `token:` (also `access_token=`), JWTs, long random strings (also lowercase or split by `-`), **any `word: value`, `word=value` or `word value` (also `word is value`) in any language whose value looks random** | text replaced by `[secret removed]`, card held |
| private word | a word or phrase from your `--private-words` file (customers, projects, people); accents and case ignored, whole words; a multi-word phrase matches across a space, `-`, `/`, or no separator at all (`Globex Corporation`, `Globex-Corporation`, `GlobexCorporation`) | replaced by `[private word removed]`, card held |
| check | ticket numbers like `ABC-1234` (also lowercase, also without the dash: `acme-4821`, `ACME4821`); secret-looking file or variable names like `prod-secrets.env`, `id_rsa`, `*.pem` (also `id-rsa`, `idrsa`, or bare, without a file extension: `prod-secrets`) | text kept, flagged: read the card |
| address | e-mail addresses, IP addresses, `localhost:PORT` | replaced by `[address removed]`, flagged |
| computer | `*.local`, `*.lan`, `*.internal`, `*.home`, the computer's own name | replaced by `[computer removed]`, flagged |
| home path | `/Users/x`, `/home/x`, `C:\Users\x`, `~/...` | replaced by `[path removed]`, flagged |
| name | git author names, their parts, the login name; accents ignored (`Jose` matches `José`); whole words only; parts of 2 or 3 letters match only with the same capitals (`Wei`, not `an`) | replaced by `[name removed]`, flagged |
| url | not `https://`, a port, a login, a query string, a fragment other than a plain anchor, a path part with `=`, `;` or `@` or a random-looking part, or a private or local host; checked raw and decoded | url dropped, flagged (held if a secret) |
| hidden | control or bidi characters | card held |
Flagged cards may be approved (you see the scrubbed text). Held cards may not.

What it cannot find (said in the README too): names of customers, projects or people it was not told about; a short or
word-like password after a keyword, in any language (`Passwort: sommer`); a digits-only value after a keyword,
however long (`code: 48291637`); secrets in an encoding other than the three above; text in a picture. The
scrubber is a help, not a proof: above every Approve button it says *This check cannot know your customers' names;
read the card.* You decide, card by card; nothing is exported unseen.

## Review page
- Listens on 127.0.0.1 only; refuses other Host headers and other Origins. Every change is a POST with the page's token.
- The token is random, made when `review` starts and valid until it stops (not one-time). Any program running as you on
  this computer can open the page and read it. yearbook is made for a computer with one user.
- An approval carries the `hash` of the card the page showed. If the card changed since (for example `collect` ran
  again), the approval is refused and the card stays private.
- There is no preview route: the review page shows each card as it will be published.
- Shows each card exactly as it would be published, with its flags. Held and unapproved flagged cards come first ("Look first").
- Buttons: **Approve** (disabled on held cards) and **Make private again**. Notices are fixed texts, never text from the link.
- "Your words": three short forms (`intro`, `highlight`, `next`), POST with the token; saving makes that card private again.
- Only one `review` at a time per state file: a lock file next to it refuses a second one, naming the lock and how to
  remove it if you are sure no review is running. Two browser tabs on the same running `review` are fine.

## Export (fail closed)
- Takes only `approved` cards that are not held, scrubs them **again**, and checks the hash. Any finding or mismatch: the card is left out and `export` exits 1, naming the card.
- One file `index.html`: inline CSS and SVG, no scripts, no fonts or images from the network, readable on a 390 px phone.
- Numbered tiles count only cards that pass export checks. Opening and highlight come first; dated cards sort stably by month; the full-year chart follows; next year is last. Highlight/chart use kind labels, not placeholder months.
- Body and lesson lines retain their public wording, including project-name prefixes. Month cards alone show their reviewed commit/project/fix chips; chart aggregate stats are not published. Internal card IDs never appear in the exported markup.
- Small chores (`tweak layout`, `more tests`, …) remain one line "N small chores"; the busiest week's chart bar carries its number. The export has its own tile styling; review retains its existing dots and layout.
- Light/dark themes, a narrow one-column layout, long-word wrapping and print styles are inline. The documented export uses the current numbered-tile layout.

## Every month (bashy schedule)
`bashy schedule add --name yearbook --cron "0 9 1 * *" -- bashy yearbook collect ...` runs `collect` only. It never approves and never exports: the new cards wait for your approval.

Opening and next-year cards with a URL show a visible Read more link in the export. The review page shows the full URL and all text paragraphs before approval.
