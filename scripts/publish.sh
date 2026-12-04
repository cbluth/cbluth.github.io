#!/bin/sh
# make publish: GitHub's main := its newest KEEP commits. The KEEP-1 newest already there are
# made again, each with its own tree, message, names and dates (so while nothing drops off,
# they come out the same), and a new commit of local HEAD's tree goes on top; older ones drop
# off. Local history, branches and tags never leave this machine. Refuses if origin/main moved
# since the last fetch. The message is always "cbluth".
#
#   scripts/publish.sh [KEEP]   (default 3)
set -eu

keep=${1:-3}
msg=cbluth

branch=$(git branch --show-current)
if [ "$branch" != main ] && [ -z "${ANY_BRANCH:-}" ]; then
	echo "on $branch, not main: publish replaces the live site with this branch (ANY_BRANCH=1 to do it anyway)"
	exit 1
fi
[ -z "$(git status --porcelain)" ] || echo 'note: uncommitted changes are not published; commit them first'

tree=$(git rev-parse 'HEAD^{tree}')
if [ "$(git rev-parse -q --verify 'origin/main^{tree}' || true)" = "$tree" ] &&
	[ "$(git log -1 --format=%B origin/main 2>/dev/null)" = "$msg" ]; then
	echo "nothing to publish: GitHub's main already has this tree and message"
	exit 0
fi

# the newest keep-1 public commits, oldest first, made again on each other (the message as
# it's stored: git log adds a newline)
parent=
if git rev-parse -q --verify origin/main >/dev/null; then
	field() { git -c log.date=raw log -1 --format="$1" "$old"; } # raw dates: unix seconds and zone
	for old in $(git rev-list --reverse --max-count=$((keep - 1)) origin/main); do
		parent=$(
			export GIT_AUTHOR_NAME="$(field %an)" GIT_AUTHOR_EMAIL="$(field %ae)" GIT_AUTHOR_DATE="$(field %ad)"
			export GIT_COMMITTER_NAME="$(field %cn)" GIT_COMMITTER_EMAIL="$(field %ce)" GIT_COMMITTER_DATE="$(field %cd)"
			git cat-file commit "$old" | sed '1,/^$/d' | git commit-tree "$old^{tree}" ${parent:+-p "$parent"}
		)
	done
fi
new=$(git commit-tree "$tree" ${parent:+-p "$parent"} -m "$msg")

git push --force-with-lease=main:origin/main origin "$new:refs/heads/main"
echo "published $(git rev-parse --short "$new") = tree of local $(git rev-parse --short HEAD);" \
	"main keeps $(git rev-list --count "$new") commit(s)"
