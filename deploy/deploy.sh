#!/usr/bin/env bash
# Deploy the committed code (HEAD) to the server. Run from Git Bash on your PC:
#   deploy/deploy.sh ubuntu@<server-ip> [--seed]
# Set HR_SSH_KEY to your private key file if it is not ssh's default.
# The first run installs Docker, opens ports 80/443 and generates secrets.
set -euo pipefail

TARGET="${1:?usage: deploy/deploy.sh user@server-ip [--seed]}"
SEED="${2:-}"
IP="${TARGET#*@}"
SITE="${IP//./-}.sslip.io"
SSH=(ssh -o StrictHostKeyChecking=accept-new)
[ -n "${HR_SSH_KEY:-}" ] && SSH+=(-i "$HR_SSH_KEY")

cd "$(git rev-parse --show-toplevel)"
if [ -n "$(git status --porcelain)" ]; then
  echo "note: uncommitted changes are not deployed (deploying $(git rev-parse --short HEAD))"
fi

echo "== uploading $(git rev-parse --short HEAD)"
git archive --format=tar HEAD | "${SSH[@]}" "$TARGET" \
  'rm -rf ~/hireready/app.new && mkdir -p ~/hireready/app.new && tar -x -C ~/hireready/app.new \
   && rm -rf ~/hireready/app && mv ~/hireready/app.new ~/hireready/app'

if ! "${SSH[@]}" "$TARGET" 'test -f ~/hireready/.env && docker info >/dev/null 2>&1'; then
  echo "== first-time server setup"
  "${SSH[@]}" "$TARGET" "sudo bash ~/hireready/app/deploy/server-setup.sh '$SITE' \"\$(whoami)\""
fi

# a fresh login picks up membership of the docker group
"${SSH[@]}" "$TARGET" "bash ~/hireready/app/deploy/remote.sh $SEED"
