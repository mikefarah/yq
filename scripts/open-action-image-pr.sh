#!/bin/bash
# Opens, or updates, the PR that pins newly published GitHub Action images.
# Run by the "Release Docker GitHub Action" workflow on a checkout of master.
# Needs VERSION, YQ_DIGEST, ACTION_DIGEST and GH_TOKEN
set -euo pipefail

cd "$(dirname "$0")/.."

branch=automated/action-image
title="Update the GitHub Action to yq $VERSION"

./scripts/pin-action-digests.sh "$YQ_DIGEST" "$ACTION_DIGEST"
if git diff --quiet -- action.yml github-action/Dockerfile; then
  echo "master already pins these images"
  exit 0
fi

git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
git switch --quiet --force-create "$branch"
git commit --quiet -m "$title" -- action.yml github-action/Dockerfile
# only this script uses the branch: replace whatever an earlier run left
git push --quiet --force origin "HEAD:refs/heads/$branch"

body=$(mktemp)
trap 'rm -f "$body"' EXIT
cat > "$body" << EOF
> Opened automatically by the "Release Docker GitHub Action" workflow.

Pins the images published for yq $VERSION, so that \`mikefarah/yq@v4\` can use it:

- \`mikefarah/yq:4@$YQ_DIGEST\`
- \`mikefarah/yq:4-githubaction@$ACTION_DIGEST\`

Until this is merged, the "Verify action.yml image digest" check fails on master and other PRs.

If no checks have run on this PR, approve them, or close and reopen it. GitHub holds them back on PRs opened by a workflow.

After merging, move the \`v4\` tag to the merged commit:

\`\`\`bash
git fetch origin master
git tag -f v4 -m "releasing v$VERSION" <merged commit>
git push -f origin v4
\`\`\`
EOF

# --head also matches branches in forks, so leave those out
pr=$(gh pr list --head "$branch" --base master --state open \
  --json number,isCrossRepository --jq '[.[] | select(.isCrossRepository | not)][0].number // empty')
if [ -n "$pr" ]; then
  gh pr edit "$pr" --title "$title" --body-file "$body"
else
  gh pr create --base master --head "$branch" --title "$title" --body-file "$body"
fi
