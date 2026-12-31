#!/usr/bin/env bash
# Every command, flag, setting, tool, slash command and page the skill about-smithy names exists in the code. The
# check is a Go test, which sees the binary's own tables; it runs here too because a change of skill text runs no Go job.
set -euo pipefail
cd "$(dirname "$0")/../.."
go test -count=1 -run '^TestAboutSmithy' ./apps/cli/cmd/smithy
