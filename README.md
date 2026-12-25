<p align="center"><img src="web/static/icon.svg" width="76" alt="Tiltyard"></p>
<h1 align="center">Tiltyard</h1>
<p align="center"><b>A self-hosted GPT Prompt Engineer alternative in Go.</b><br>Prompts compete on your own examples. People judge without names, and a sealed final says how sure the result is.</p>

![A finished contest: five prompts with their rating, range, answer length and cost](docs/screenshots/table.jpg)

Tiltyard is a tournament ground for prompts. You describe a task and add examples, several prompts answer them, and people, exact rules or a model decide which answer is better. The last word belongs to a final on examples that nobody has seen. If the numbers do not allow a decision, it says "no clear winner yet". It is one Go binary with a SQLite file.

The screenshots show the demo. The bicycle shop, its mails, the prompts, the prices and the judgements are invented, and no model was asked.

## What it does

**Set up a contest**
- Add examples by hand or from a CSV file, with an expected answer or a description of a good one
- Put part of them under seal. Sealed examples are hidden from everybody, managers, models and the API included, until the final
- Enter whole prompts, take them from the library, or let a connected model propose some
- Copy a contest with its examples and candidates

**Judge without names**
- Two answers side by side, chosen with the keys 1, 2 and 3. The sides are drawn for each judge, and the address of a pair is random
- While a round is open, candidate pages, exports, reports and the API hide its answers
- One to five people for each pair, and a list of the pairs on which they disagree
- Exact rules instead of people: the expected text, a number within a distance, valid JSON with certain fields, forbidden words, a longest length
- Or a model that sees each pair in both orders. A judgement that flips with the order counts as a tie

![Two answers without names, waiting for a decision](docs/screenshots/pair.jpg)

**Know how sure the result is**
- A rating with a range for every prompt. The table says so when the leader could still be ahead by chance
- Prompts that are clearly behind leave early, so their remaining answers are not needed
- The final uses an exact test, corrected for the number of finalists. The number of examples is fixed before the seal is broken
- A public calculator shows how many examples a fair comparison needs
- The same results and the same seed always give the same table

![A final with a clear winner on ten sealed examples](docs/screenshots/final.jpg)

![A final without a clear winner](docs/screenshots/undecided.jpg)

**Find the part that matters**
- Build prompts from interchangeable parts: role, instructions, examples and format
- See for each part whether it helps, hurts or makes no clear difference

![Effect of each part of a prompt with its range](docs/screenshots/parts.jpg)

**Costs under a ceiling**
- An estimate before the start, and a ceiling in requests and dollars for each contest
- The highest possible cost is set aside before a request leaves, so many requests at once cannot spend the same money
- Answers are recorded. The same prompt with the same example is not paid for again, also in another contest
- When the server stops while answers are out, they count in full and are not sent again until a person says so

**Keep and pass on**
- A champion for each contest, available to your own programs through the API
- New seasons: challenge the champion later with new prompts and new sealed examples
- Families of prompts with the differences word by word
- A report to print or to share with a link that ends, and CSV files that are safe to open in a spreadsheet

![Overview with open rounds and pairs to judge](docs/screenshots/dashboard.jpg)

![Calculator for the number of examples](docs/screenshots/calculator.jpg)

## Works without a model

Copy the missing prompts from the page, a CSV file or the API, run them in any tool, and paste or import the answers. Judging, rules, ratings, finals and reports need no connection. Only three things do: letting a model answer the examples, letting it judge, and letting it propose prompts.

## Use it from a program

Create a key under **API keys** and put it into `API_KEY`. This reads the table of the first contest:

```bash
curl http://localhost:8080/api/v1/contests/1/table \
  -H "Authorization: Bearer $API_KEY"
```

This adds a candidate:

```bash
curl http://localhost:8080/api/v1/contests/1/candidates \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"name": "Short and plain", "prompt": "Answer in one sentence.\n\n{{input}}"}'
```

`GET /api/v1/contests/{id}/missing` lists the answers an open round still needs, with the messages to send. `POST /api/v1/contests/{id}/answers` takes them back. The page `/docs` describes every address.

![Home page](docs/screenshots/home.jpg)

![Administration](docs/screenshots/admin.jpg)

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Models, prices and ceilings, finals, champions, shared reports, names of judges, team, API keys, activity log |
| Editor | Contests, examples, candidates, practice rounds, answers, judging |
| Viewer | Read and export, no judging |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/gpt-prompt-engineer-alternative-source-code.git
cd gpt-prompt-engineer-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Any service with an OpenAI-compatible chat completions address works, a local one included. A manager then enters prices and a ceiling for each contest under **Setup**. Without a ceiling nothing is sent. Tiltyard brings no prices of its own.

`WORKERS` sets how many requests run at the same time (4), and `ANSWER_SECONDS` how long one may take (120).

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/contest     ratings, tests, drawing of pairs, rules, tables
internal/app         contests, judging, finals, reports, API
web                  templates, styles, scripts
```

The statistics are in `internal/contest`, with tests that play thousands of contests with a known winner and with equal candidates.

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- A final assumes that its examples are independent and resemble your real work. No test can check that for you.
- A judge can recognise the style of a prompt, above all their own. A contest can keep authors away from their own prompts.
- Text inside an example or an answer is sent to a judging model as data, and the model is told so. A model can still be fooled. Compare it with people.
- The model connection was tested with a local stand-in, not with a commercial service.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Tiltyard is an independent project with its own code and design. It is not affiliated with, endorsed by or derived from GPT Prompt Engineer or OpenAI. Product names belong to their owners and are used only to describe what this software is an alternative to.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
