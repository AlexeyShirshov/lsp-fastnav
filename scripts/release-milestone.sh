#!/usr/bin/env bash
# Release-milestone automation for fastnav, modeled on pginline.
#
# resolve: read a merged release/* PR targeting main and emit the exact
#   version/tag/merge-commit outputs. Refuses anything that is not a merged,
#   same-repository release PR whose merge commit is an ancestor of main.
# prepare: create and push the annotated release tag at the verified merge
#   commit. Idempotent when the tag already points at that commit; refuses
#   to move an existing tag.
set -euo pipefail

fail() {
	echo "::error::$*" >&2
	exit 1
}

resolve() {
	: "${RELEASE_PR:?RELEASE_PR is required}"
	: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"

	local pr_json
	pr_json=$(gh pr view "$RELEASE_PR" --repo "$GITHUB_REPOSITORY" \
		--json state,mergedAt,baseRefName,headRefName,isCrossRepository,mergeCommit) \
		|| fail "cannot read PR #$RELEASE_PR in $GITHUB_REPOSITORY"

	local state merged_at base head cross merge_commit version tag
	state=$(jq -r '.state // ""' <<<"$pr_json")
	merged_at=$(jq -r '.mergedAt // ""' <<<"$pr_json")
	base=$(jq -r '.baseRefName // ""' <<<"$pr_json")
	head=$(jq -r '.headRefName // ""' <<<"$pr_json")
	cross=$(jq -r '.isCrossRepository | tostring' <<<"$pr_json")
	merge_commit=$(jq -r '.mergeCommit.oid // ""' <<<"$pr_json")

	[ "$state" = "MERGED" ] || fail "PR #$RELEASE_PR is not merged (state=$state)"
	[ -n "$merged_at" ] && [ "$merged_at" != "null" ] || fail "PR #$RELEASE_PR has no merge timestamp"
	[ "$base" = "main" ] || fail "PR #$RELEASE_PR targets '$base', not main"
	[ "$cross" = "false" ] || fail "PR #$RELEASE_PR comes from a fork"
	if [[ ! "$head" =~ ^release/([0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?)$ ]]; then
		fail "PR #$RELEASE_PR head '$head' is not a release/X.Y.Z branch"
	fi
	version=${BASH_REMATCH[1]}
	[[ "$merge_commit" =~ ^[0-9a-f]{40}$ ]] || fail "PR #$RELEASE_PR has no valid merge commit"

	local compare_status
	compare_status=$(gh api "repos/$GITHUB_REPOSITORY/compare/$merge_commit...main" --jq '.status') \
		|| fail "cannot compare $merge_commit with main in $GITHUB_REPOSITORY"
	case "$compare_status" in
	ahead | identical) ;;
	*) fail "merge commit $merge_commit is not an ancestor of main (compare status=$compare_status)" ;;
	esac

	tag="v$version"
	local out=${GITHUB_OUTPUT:-/dev/stdout}
	{
		echo "version=$version"
		echo "tag=$tag"
		echo "commit=$merge_commit"
	} >>"$out"
	echo "Resolved PR #$RELEASE_PR: head=$head tag=$tag commit=$merge_commit"
}

prepare() {
	: "${RELEASE_TAG:?RELEASE_TAG is required}"
	: "${VERIFIED_COMMIT:?VERIFIED_COMMIT is required}"

	[[ "$RELEASE_TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] \
		|| fail "tag '$RELEASE_TAG' is not a vX.Y.Z release tag"
	[[ "$VERIFIED_COMMIT" =~ ^[0-9a-f]{40}$ ]] || fail "verified commit '$VERIFIED_COMMIT' is not a full SHA"

	local listing plain peeled existing
	listing=$(git ls-remote origin "refs/tags/$RELEASE_TAG*") || fail "cannot list remote tag $RELEASE_TAG"
	plain=$(awk -v ref="refs/tags/$RELEASE_TAG" '$2 == ref {print $1}' <<<"$listing")
	peeled=$(awk -v ref="refs/tags/$RELEASE_TAG^{}" '$2 == ref {print $1}' <<<"$listing")
	existing=${peeled:-$plain}
	if [ -n "$existing" ]; then
		[ "$existing" = "$VERIFIED_COMMIT" ] \
			|| fail "tag $RELEASE_TAG already points at $existing, not $VERIFIED_COMMIT"
		echo "Tag $RELEASE_TAG already exists at $VERIFIED_COMMIT"
		return 0
	fi

	# Annotated tags embed a tagger identity, and CI runners have none
	# configured; without this, git tag -a fails with "Committer identity
	# unknown" (regression covered in TestReleaseMilestonePrepare).
	if ! git config user.name >/dev/null 2>&1; then
		git config user.name "github-actions[bot]"
	fi
	if ! git config user.email >/dev/null 2>&1; then
		git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
	fi
	git tag -a "$RELEASE_TAG" -m "$RELEASE_TAG" "$VERIFIED_COMMIT" \
		|| fail "cannot create tag $RELEASE_TAG at $VERIFIED_COMMIT"
	git push origin "refs/tags/$RELEASE_TAG" || fail "cannot push tag $RELEASE_TAG"
	echo "Created tag $RELEASE_TAG at $VERIFIED_COMMIT"
}

case "${1:-}" in
resolve) resolve ;;
prepare) prepare ;;
*)
	echo "usage: $0 <resolve|prepare>" >&2
	exit 2
	;;
esac
