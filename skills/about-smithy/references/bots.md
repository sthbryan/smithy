# Bots, chat apps and routines

A bot is a file, `~/.smithy/bots/<name>.md`: a short header and its instructions. Everyone starts with one; the **main bot**
(`bots.main`) is who Home writes to. A bot has the same tools as the others, runs on any agent, and needs no chat app.

## Make a bot

- **The person, on the web**: Bots > New bot (`#/newbot`). It offers some ready to use (one that leads the others, a reviewer, a researcher, a tester,
  a writer, one for ideas) or their own: name, face, instructions, what it runs on, where it answers. As a file, `like: reviewer`.
- **You, in a bot's conversation**: the tool `bot`, action `propose`. They confirm with a button.
- **You, anywhere else**: write the file. The name has up to 32 lowercase letters, digits, `-` or `_`.

```markdown
---
about: Reviews pull requests and says what would break.
autonomy: manual
---
You review pull requests. Read the change with `gh pr view` and `gh pr diff`, and the code around it. Say what would break,
the worst first, with file and line. When there is nothing, say so in one line. Change nothing and merge nothing.
```

| Header | |
|---|---|
| `about` | what it is for, one line |
| `autonomy` | `manual` asks before it merges or turns a routine on, `auto` does not; unset, as Smithy is set (`auto.merge`). `auto` only when they chose it |
| `model` or `role` | what it runs on: `<agent>` or `<agent>:<model>`, or a role of the roster; unset, the model of new sessions |
| `effort`, `skills` | its effort; installed skills it gets, separated by commas |

It counts for new conversations at once, no restart. To try it: pick it on Home, or `/bots` in the terminal. Edit or
delete it on its page; a deleted one goes to `~/.smithy/bots/archived/`.

## Connect a chat app

Three things: a bot made in that app (theirs to do), its token, and an entry for the channel. **On the web**: Settings >
Channels > Add a channel asks for all of it, says where each id is, and can send a test message. **By command**, Discord:

1. They, at discord.com/developers/applications: New Application; on **Bot** turn on **Message Content Intent**, then Reset Token
   and copy it.
2. They invite it, with the Application ID of General Information:
   `https://discord.com/oauth2/authorize?client_id=<application id>&scope=bot&permissions=309237746752`
3. They, in their own terminal: `smithy auth set discord`, and paste the token (it does not show).
4. They give you two ids (User Settings > Advanced > Developer Mode, then right-click > Copy ID): the channel's and their own.
5. You read `smithy config get connect.channels` (exit 3: none yet) and write the whole list back with the new entry:

```bash
smithy config set connect.channels '[{"name": "reviews", "app": "discord", "channel": "<channel id>", "mode": "chat",
  "as": "reviewer", "project": "<project folder>", "users": ["<their user id>"]}]'
```

It works in a few seconds, no restart. They write in that channel; each message opens a thread, which is one conversation.

| Field | |
|---|---|
| `name` | what you call the channel here; a routine names it in `--channel` |
| `as` | the bot that answers; without it, the main bot |
| `mode` | `chat` talks; `notify` only sends notices |
| `users` | who is heard. Empty: nobody. Ids in quotes |
| `project` | the folder it works in |
| `trigger` | `tag`: only messages that mention it; unset, all |

Slack: `smithy auth set slack` (xoxb-…) and `smithy auth set slack_app` (xapp-…, Socket Mode on), invite the bot to the channel.
Telegram: `smithy auth set telegram` (from @BotFather), a group with Topics on and the bot an admin that manages topics.
It does not answer: `references/trouble.md`. The daemon must run: `smithy daemon install` keeps it on.

## Ask several bots the same thing

- **On the web**: Home > the button that says who you write to > **Ask several**, tick them (2 to 12), write, send. Each
  answers in a conversation of its own and one page shows all the answers; there you can write to all again or press
  **Make one answer**.
- **In any conversation with a bot**: name them, "ask @reviewer, @docs and @ideas whether we can ship today". It asks each and
  tells you what all said. That is the way in the terminal (`/bots`, enter on one, then write) and in a chat app.
- **You, inside Smithy**: the tool `send` once for each bot by name (in a bot's conversation the tool `bot`, action `ask`). The
  answers come back to you as messages.
- There is no command for it. The names are those of the files in `~/.smithy/bots`, plus `smithy` and `ideas`, which come with it.

## A group: one chat with several bots

- **On the web**: Bots > **New group**, or the same button in the list of Home that says who you write to. A name, two to 12
  bots, a project. It stands with the bots, with their faces as its picture.
- `@name` asks that bot, `@everyone` all of them; the box completes the names. With no name, the bot they wrote to last
  answers, at first the first of the group. The box says who that is.
- Each reads what was said since its last turn, and answers as itself, with its own model, instructions and permissions. A
  question or a permission it needs shows in the group with its name. Its own chat with the person is another conversation.
- Bots can ask each other with an @. Once all it asked have answered, a bot gets a turn to go on. They can give each other up to
  12 turns between two messages of the person; then the group says so and waits.
  **Stop** ends the work of all.
- The **...** menu has the name and the bots, and Archive. A click on a bot's name in the chat shows how it worked.
- In the terminal a group shows in the list of sessions, to read and to write in; it is made on the web. Chat apps have no groups.
- Asking several (above) is for answers that do not influence each other; a group is for bots that talk about the same thing.

## A big job for several

A bot can split a job between other bots and coding sessions, check what comes back and give one answer. Any bot does it when
asked ("give the parts to several sessions"). For one with only that job: New bot > **Lead**. Whoever got work sends
its result back by itself, and nobody gets more rights by it: what needs the person's yes still asks them. Its page and the
conversations show who wrote to whom.

## Something that runs by itself

A routine is a prompt a bot runs on time or on an event. Ask any bot for it ("every weekday at nine, tell me what merged"), or on
the web Automations > New automation, or:

```bash
smithy cron add digest --prompt "Tell what merged since yesterday" --when "weekdays at 9:00" --tz America/Bogota \
  --dir <project folder> --channel reviews --as reviewer
smithy cron add new-prs --prompt "Review each new pull request" --github pr_opened --dir <project folder> --channel reviews --as reviewer
```

- It is on at once. Say when it runs and that `smithy cron disable <name>` stops it. `smithy cron list`, `smithy cron run <name>`,
  `smithy cron history <name>`.
- `--channel` is the `name` of a `chat` channel that already works, and only then `--as` picks the bot. Without `--channel` the
  prompt opens a coding session instead.
- Other starts: `--github pr_red`, `--github issue_labeled --label bug`, `--watch <path>`, `--webhook`, `--cron "0 9 * * 1-5"`. The
  GitHub ones need `gh` signed in; with a channel they look every 15 minutes.
- Once, later ("look again in an hour"): ask in the conversation; the agent there has the tool `wake`.

## Who merges, and what it tells you

`auto.merge` for every bot, or `autonomy` for one: `manual` asks with a button each time, auto merges once the checks pass. The
person says it in the chat ("work in auto mode") and confirms.
A bot too loud: right-click it > Mute, or `smithy config set notify.mute bot:<name>` (a list with commas): its notices wait in the inbox.
