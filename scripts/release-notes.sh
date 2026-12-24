#!/usr/bin/env bash
# release-notes.sh TAG prints the notes of the release TAG as Markdown: the
# message of the tag, if it has one, under Highlights, then the subjects of
# the commits since the version tag before it, which are Conventional Commits,
# under Breaking changes, Features and Fixes. Commits that change nothing for
# a user (docs, test, build, …) are left out. A line ends with the number of
# its pull request, which GitHub links, or else with the commit's hash.
# REPO_URL, if set, adds a link to all of the changes.
#
# The heading "Breaking changes" is a contract: an app that has updated itself
# finds it in the published notes, to say that there are some.
set -euo pipefail

tag=${1:?usage: release-notes.sh TAG}
previous=$(git describe --tags --abbrev=0 --match 'v*' "$tag^" 2>/dev/null || true)

# Only an annotated tag has a message: asked for a lightweight one's, git
# gives the commit's. The message is Markdown, and stays as it is.
highlights=''
if [[ $(git for-each-ref --format='%(objecttype)' "refs/tags/$tag") == tag ]]; then
	highlights=$(git for-each-ref --format='%(contents)' "refs/tags/$tag")
	signature=$(git for-each-ref --format='%(contents:signature)' "refs/tags/$tag")
	# $(…) drops the blank lines before the signature.
	highlights=$(printf '%s' "${highlights%"$signature"}")
	[[ -z $highlights ]] || highlights+=$'\n'
fi

breaking='' features='' fixes=''
subject_re='^([a-z]+)\(([^)]+)\)(!?): (.*)$'
pull_re='^(.*) \((#[0-9]+)\)$' # as GitHub ends the subject of a squash merge
while IFS=$'\t' read -r hash subject; do
	[[ $subject =~ $subject_re ]] || continue
	type=${BASH_REMATCH[1]} scope=${BASH_REMATCH[2]} bang=${BASH_REMATCH[3]} text=${BASH_REMATCH[4]}
	ref=$hash
	if [[ $text =~ $pull_re ]]; then
		text=${BASH_REMATCH[1]} ref=${BASH_REMATCH[2]}
	fi
	# Subjects are plain text: nothing in them is markup, or mentions anyone.
	text=$(sed -e 's/[][\\`*_|~#]/\\&/g' -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' -e 's/@/@<!-- -->/g' <<<"$text")
	line="- **$scope:** $text ($ref)"$'\n'
	case $bang$type in
	!*) breaking+=$line ;;
	feat) features+=$line ;;
	fix | perf | revert) fixes+=$line ;;
	esac
done < <(git log --reverse --format='%h%x09%s' "${previous:+$previous..}$tag")

section() {
	[[ -z $2 ]] || printf '## %s\n\n%s\n' "$1" "$2"
}
section 'Highlights' "$highlights"
section 'Breaking changes' "$breaking"
section 'Features' "$features"
section 'Fixes' "$fixes"
if [[ -n ${REPO_URL:-} && -n $previous ]]; then
	printf '**Full Changelog**: %s/compare/%s...%s\n' "$REPO_URL" "$previous" "$tag"
fi
