# Setup

Bots, chat apps, routines and everything else in Smithy: the skill **about-smithy**.

## Steps

- **Up front** ("use-smithy setup"):
  1. Run `smithy setup status`: what is installed, what is missing or not
     chosen yet, and the command that sets it (`--all` lists every setting).
  2. Ask in one numbered message, each with your recommendation ("yes" accepts all), only what it
     calls unset of `tasks.commit` (true, false), `tasks.ignore` (with `tasks.commit` false: gitignore, exclude)
     and `warden.merge` (auto, manual). No roster: the user runs `smithy onboard`, which finds their
     models and proposes one. Every other setting has a working default or belongs to a feature they
     turn on later. Save the answers.
  3. Show the block below and offer `smithy setup block add <file>`; add it only on a yes.
  4. If smithy is not on PATH, offer once `smithy setup path add` (one line in the user's shell
     startup file) so `smithy status` works in a terminal.
- **On first use**: a skill that needs an unset setting asks just that one (models: every
  missing roster role in one message), once, and saves it: `--repo` for answers about this repo (where
  specs go), user-level otherwise (models, merge and cleanup defaults).

## Agent instructions block

`smithy setup block add` copies this block, markers included:

<!-- use-smithy:start -->
## Agent skills

This machine has the smithy skills installed (use-smithy, smelt, warden, ledger, scout, tend,
hush, simple, pages, about-smithy). Before any software work, load the `use-smithy` skill and follow it: it says
which installed skill fits (build with smelt, parallel tasks with warden, decisions and docs
with ledger, facts with scout, open PRs with tend) and the rules they share. For a question about
Smithy itself, or to set something up in it (a bot, a chat app, a key), load `about-smithy`.

An artifact, or a page for the user to look at (a report, a chart, a mockup): write it in the temp
folder, run `smithy artifact add <file.html>` and give its link; leave no copy in the project.
<!-- use-smithy:end -->
