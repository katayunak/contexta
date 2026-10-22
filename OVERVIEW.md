# Contexta

**AI can write code in minutes. Contexta gives it the product knowledge to write the right code.**

Contexta is where a product team keeps what it has decided: business rules, designs, technical agreements and test plans. Every piece is reviewed and approved by the right people, so everyone can trust it. People and AI coding assistants build from this one source, and when something changes, Contexta shows straight away who and what is affected.

> Written for managers and other non-technical readers. For setup and configuration, see the [README](README.md).

## In one minute

- **The slow part has moved.** AI assistants write code fast, but they only know what they are told. Gathering product knowledge for them, and redoing work they built from outdated knowledge, is now where the time goes.
- **Contexta tackles both.** It keeps every product decision approved and current, and hands it to people and AI assistants ready to use.
- **AI does the writing; people make the decisions.** AI drafts the documentation, the Product Manager and the engineering lead approve it, and AI never changes a decision on its own.
- **Changes don't get lost.** When a rule changes, Contexta shows which teams, apps and tests are affected, before the change turns into a bug.
- **It works today** as a prototype with two demo products. Next: instructions for each role's AI assistant, sign-in for whole teams, and turning approved knowledge into Jira tasks.

## Why this matters now

AI coding assistants such as Claude Code, Cursor and GitHub Copilot can build a feature in a fraction of the time it used to take. But an assistant only knows the code in front of it and whatever someone pastes into the chat. It doesn't know your business rules, last week's design decision, or what changed yesterday.

So in many teams today:

- **Every task starts with a search.** Someone collects context from wiki pages, tickets and chat threads, pastes it into the assistant, and does it all again for the next task.
- **Outdated knowledge gets built fast.** An assistant that reads last month's rule builds last month's rule, quickly and confidently. The mistake shows up in testing or in production, and the work is done twice.
- **Changes reach other teams late.** When a decision changes, the people and assistants working on the other platforms are often the last to know.

**With AI, speed no longer depends on how fast code is written. It depends on how fast the right knowledge reaches whoever, or whatever, writes it.**

## How Contexta speeds up development

### 1. Every AI assistant starts with the right knowledge

Contexta keeps a **main context** for each product: one readable picture of the whole product, built only from approved knowledge. Each role (backend, web, iOS, Android, QA and so on) also gets a file with just what that role needs.

Teams save these files next to their code and point their AI assistants at them once. From then on, the assistants read them at the start of every task: no more copying from wikis and chats, and no more guessing which version is right. When the knowledge changes, the main context is marked out of date, and a fresh copy is one click away.

### 2. AI does the paperwork; people make the decisions

Writing things down is the step teams usually skip. Contexta makes it cheap:

- **AI drafts knowledge from the code.** A built-in guide tells each person what is worth writing down for their role, and gives them ready-made instructions for their own AI assistant, which writes the drafts. People check them and submit them for review.
- **AI writes the product summary.** When a lead asks for it, AI turns the approved knowledge into a readable main context. Every paragraph names its sources, so anyone can check it.
- **People approve.** Every contribution is reviewed by the right person. The AI-written main context counts only once the Product Manager and the engineering lead (the product's *supervisor* in Contexta) have both approved it.

### 3. Changes reach every team before they become bugs

Each piece of knowledge is linked to what it depends on: a test plan to the rule it checks, a screen to the service it calls. So Contexta can show:

- **who and what a change affects**, on every platform, before it is accepted;
- **contradictions**, such as two approved documents giving different values for the same rule;
- **what has gone out of date** because something it relies on changed;
- **gaps and open questions**, such as a rule that no test covers yet.

Contexta flags these. It never quietly picks a winner or fills in a missing fact: people decide.

### 4. Teams build new features side by side

While a feature is being built, it gets its own workspace in Contexta. Backend, web and mobile see each other's approved decisions as they happen, instead of at the end. When the feature is done, the engineering lead adds it to the product's official knowledge in one step.

## An example: one rule change, five teams

*Bill is a demo product that comes with Contexta. Its customers pay their bills on web, iOS and Android, and one of its goals is that no customer is charged twice for the same bill.*

The Product Manager changes the duplicate-payment rule: a second identical payment within **10 minutes** (it used to be 5) now needs the customer's confirmation. The backend team updates its part. The QA test plan still checks **5 minutes**.

| | Without Contexta | With Contexta |
|---|---|---|
| **When the rule changes** | The PM announces it in a meeting or a chat. Some teams hear about it. | The PM sees what the change affects: the payment API, a related rule and the QA test plan, and possibly the web and mobile payment screens, each with its owner. |
| **Afterwards** | Tests keep checking the old rule. An AI assistant asked to write more tests reads the old plan and repeats "5 minutes". | Contexta flags the contradiction (the rule says 10 minutes, the test plan says 5) and shows that the test plan was last checked against the old rule. AI assistants are told not to guess when sources disagree, but to ask the owner. |
| **When it's caught** | Late: in a confusing test failure, or when a customer pays the same bill twice without a warning. | Early: the QA owner updates the plan before release, and the flag clears. |

A small fix made early, instead of rework (or an unhappy customer) later.

## How much faster?

We haven't measured Contexta on a real team yet; that is what the pilot below is for. This is where we expect the time to come back:

| | Today | With Contexta |
|---|---|---|
| Giving an AI assistant the product knowledge | Copied from several places, for every task | Saved next to the code once, refreshed in one click |
| Learning that a decision changed | A meeting, a chat or a failing test | Flagged as soon as the change is accepted, with the owner of everything it affects |
| Work built on an outdated rule | Found in QA or production, then redone | Contradictions flagged before release; assistants told to ask instead of guessing |
| Keeping documentation up to date | Manual, so it gets skipped | Drafted by AI, checked by people |
| Bringing a new person, or a new AI session, up to speed | Asking around | One approved picture of the product, with open questions marked |

> **A quick example (replace with your own numbers).** A team of 8 engineers each starts 2 AI-assisted tasks a day and spends 10 minutes per task gathering context: about 13 hours a week. At under a minute per task, the team gets back about 12 hours a week, roughly a third of one engineer's time, before counting the rework that no longer happens.

### Targets for the pilot

| What we measure | Target |
|---|---|
| Product rules broken by AI assistants, replaying 15–20 real past tasks with and without Contexta | At least 40% fewer, at no extra AI cost |
| Time to give an AI assistant the knowledge for a task | Under 1 minute |
| When a rule changes, the share of truly affected places Contexta flags | At least 9 in 10 |
| The share of flags that really needed attention | At least 7 in 10, so people don't learn to ignore them |
| People adding knowledge without being asked, in weeks 4–8 | At least once a week per role |
| Bugs caused by mismatched requirements, and a new engineer's time to a first change | Going down |

The replay test gives a first answer within weeks; bug counts take months to move.

## Built to be trusted

- **AI drafts, people approve.** AI never changes a decision, and every paragraph it writes names its sources. Contexta checks each answer and warns when the AI takes a side in a contradiction or states something its sources don't. The main context counts only once people approve it, and everything else AI writes is built from it and says so.
- **Out of date is labelled out of date.** When the knowledge behind the main context changes, Contexta says so and why. It never presents an old version as current.
- **Your data stays under control.** AI is optional and off by default, and Contexta works fully without it. When it is on, only approved product knowledge is sent: never people's names or emails, drafts or reviews. Free AI plans may let the provider use what you send, so confidential products need a paid plan your company has approved.
- **Predictable AI costs.** AI runs only when someone clicks **Generate**, **Fix** or **Update**: a lead for the main context, a role's member or its team lead for that role's instructions. It never runs on its own because knowledge changed.
- **No lock-in.** Knowledge is stored as plain text files. Contexta uses Google Gemini today and is built so other AI providers can be added.

## How it fits with the tools you already use

Contexta doesn't replace your tools. It feeds them.

| Tool | Great at | What Contexta adds |
|---|---|---|
| Confluence, Notion | Writing and sharing pages | Pages go out of date quietly. Contexta keeps each decision approved and versioned, and shows who is affected when it changes. |
| Jira | Tracking the work to do | A closed ticket buries its decision. Contexta holds the product as it stands today. |
| AI coding assistants | Writing code fast | They know the code, not the product. Contexta gives them the approved product knowledge. |

## Where we are today

- **A working prototype** with a demo product, Bill, and Contexta's own product context, waiting for review in Contexta itself. Everything described above works today.
- **AI writing** works with Google Gemini, or in a demo mode that needs no AI account.
- **Not ready for a whole team yet.** There is no sign-in: you pick who you are "acting as", which is fine for a demo but means approvals can't be verified. Sign-in and secure hosting come before any team pilot.

**See it yourself:** open the Bill product. The **Overview** shows the duplicate-payment contradiction, **Changes & Impact** shows everything the rule affects, and the **Context graph** shows how the whole product connects.

## What's next

Where this is heading: a decision made in the morning reaches every person and every AI assistant on every platform the same day, with the follow-up work already drafted as Jira tasks, waiting for people to approve.

**Next**

- **AI instructions for each role.** Short, focused instructions for each role's AI assistant (backend, iOS, QA and so on), written by AI from the approved main context when the role asks, and approved by the team's lead: the Product Manager for the product team, the Engineering Manager for the tech team. When a part isn't right, the lead selects it and the AI fixes only that part. Being built.
- **Ready for team use.** Sign-in, secure hosting and an approved AI plan, so a whole team can work in Contexta together.

**Planned**

- **From approved knowledge to Jira tasks.** When a feature's knowledge is approved, AI proposes the tasks for each team (backend, web, iOS, Android, QA), each linked to the rules it implements. A lead reviews and edits the list, and Contexta creates the tickets in Jira. When a rule changes later, Contexta flags the open tickets based on the old version.
- **AI assistants ask Contexta directly.** Instead of using saved files, assistants such as Claude Code, Cursor and Copilot ask Contexta for exactly the approved knowledge a task needs, through MCP, an open standard for connecting AI assistants to other tools.
- **Connected to GitHub.** Knowledge lives next to the code, contributions become pull requests, and each pull request lists the teams and tests its change affects.

**Ideas we're exploring**

- **Alerts where people already work:** a Slack or Teams message when a rule you depend on changes.
- **Coverage at a glance:** for every rule, whether each platform has built it and QA has tested it.
- **A head start from existing docs:** import pages from Confluence, Notion or Google Docs instead of starting from a blank page.
- **Code and knowledge in sync:** a warning when code changes but the knowledge that describes it doesn't.
- **Your choice of AI:** more AI providers, so each company can use the one it already trusts.

## The pilot we propose

Six to eight weeks with one real product team, measured against the targets above. To start, we need:

1. **A product team:** a Product Manager, an engineering lead, engineers for each platform the product runs on, QA, and one champion.
2. **Two or three recent stories** where a change didn't reach a team in time. They become the first test cases.
3. **A decision on AI:** which provider and plan we may use for product knowledge.
4. **A baseline, starting now:** tag the bugs caused by mismatched requirements, so we can show the difference.
5. **Time to get Contexta ready for team use** (sign-in and secure hosting) before the pilot starts.

If the pilot meets its targets, we have the numbers to roll Contexta out to more products. If it doesn't, we will know within weeks.

---

**More detail:** [README](README.md) (running Contexta) · [Product discovery](docs/01-product-discovery.md) (the reasoning behind it) · [AI main context](docs/04-ai-main-context.md) (how AI writing and approval work)
