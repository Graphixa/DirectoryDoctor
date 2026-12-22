# Approved review interface

The six files in [frontend/ui](../frontend/ui) reproduce DirectoryDoctor Sites version 9 (source commit `7ce721760d8ae648359757fc7215322450936601`). The repository copy runs offline. Use this version as the visual and interaction reference for desktop integration.

## Review

The dark header contains Review, Folder tree, Activity, Reset and Settings. The progress indicator counts reviewed decisions, including exclusions and revision requests. The final summary counts approvals separately.

- The queue uses semibold names, action icons, search and filters. Selecting an item shows the source, proposed path, explanation, descendants and decision controls. Narrow windows stack the panes.
- The source stays read-only. Edit the proposed path in place. Enter or blur commits a valid edit. Escape restores the previous path. A change clears the old approval. Invalid paths need correction.
- Approve & next advances through pending changes. Request changes captures a note. Exclude leaves the item in place. Activity records session events. Review plan summarises the choices and offers a simulation once outstanding decisions are resolved.
- For the Checklists conflict, compare both folders and explicitly select Merge folders. Keep both adds a numeric suffix to the incoming copy. Leave incoming in source retains that file and its source folder. Block approval until collisions are resolved. Cancel merge restores the conflict.

## Folder tree

Current and Proposed show affected paths. Pending changes appear in Proposed. Blocked, excluded and returned items stay in their original locations. Selecting a labelled entry returns to its review.

The orange Diff tab uses one scroll container with one two-column grid row per matched pair. An extra ancestor gets a hatched empty cell opposite it. Branches expand together. Parent paths can repeat to preserve alignment across different destinations. Use operation identity and relative descendant paths to match entries. Never pair by basename alone.

| Visual | Meaning |
|---|---|
| Dark green New | A proposed parent needs creating |
| Blue Move and purple Rename | Show both when parent and name change |
| Amber Archive | Relocate to an archive |
| Teal Merge | Combine contents after conflict review |
| Red minus and green plus | Old and new locations, including inherited effects |

Label the directly affected item once on each side. Descendants inherit colour and signs. Preserve readable names without strikethrough. A file targeted individually gets its own label.

## Settings and plan exchange

Download directory tree produces names, paths, node IDs, snapshot ID, model instructions, schema and an example. File contents are omitted. The user decides whether to share the export. Import by file or paste, validate, then explicitly replace the review. Replacement discards session decisions and notes. Imported decisions always start pending.

## Acceptance walkthrough

1. Check Letter Templates against People / Letters. People has New, both endpoints have Move and Rename, and descendants have no repeated badges.
2. Check Admin.docx under Interview Guides at desktop and narrow widths. Both names should start on the same baseline. Wrap a long label above them and collapse the parent from either side.
3. Approve, return and edit the path. Verify Pending. Test Escape and an invalid destination.
4. Try both Checklists collision options and inspect the retained source and renamed copy in Diff.
5. In Settings try the example and replace the review. Verify four pending changes. An incorrect snapshot ID must fail before replacement.

The DOM tests cover key behaviours. Pixel alignment, browser focus, file downloads and desktop keyboard accessibility still need manual or browser testing.
