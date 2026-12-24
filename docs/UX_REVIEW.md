# Approved review interface

The original review screens in [frontend/ui](../frontend/ui) reproduce DirectoryDoctor Sites version 9 (source commit `7ce721760d8ae648359757fc7215322450936601`). The repository copy runs offline. Use this version as the visual and interaction reference for desktop integration.

## Review

The dark header contains Plan, Review, Folder tree, Activity, Reset and Settings. The progress indicator counts reviewed decisions, including exclusions and revision requests. The final summary counts approvals separately.

- The queue uses semibold names, action icons, search and filters. Selecting an item shows the source, proposed path, explanation, descendants and decision controls. Narrow windows stack the panes.
- The source stays read-only. Edit the proposed path in place. Enter or blur commits a valid edit. Escape restores the previous path. A change clears the old approval. Invalid paths need correction.
- Approve & next advances through pending changes. Request changes captures a note. Exclude leaves the item in place. Activity records session events. Review plan summarises the choices and offers a simulation once outstanding decisions are resolved.
- For the Checklists conflict, compare both folders and explicitly select Merge folders. Keep both adds a numeric suffix to the incoming copy. Leave incoming in source retains that file and its source folder. Block approval until collisions are resolved. Cancel merge restores the conflict.

## Folder tree

Current and Proposed show affected paths. Pending changes appear in Proposed. Blocked, excluded and returned items stay in their original locations. Selecting a labelled entry returns to its review.

The orange Diff tab uses one scroll container with one grid row with a centre gutter per matched pair. An extra ancestor gets an empty cell opposite it. Branches expand together. Keep each parent path together. For moves between branches, select either endpoint to connect both rows and use Show source or Show destination to jump between them. Count the operation once per ancestor. Use operation identity and relative descendant paths to match entries. Never pair by basename alone.

| Visual | Meaning |
|---|---|
| Dark green New | A proposed parent needs creating |
| Blue Move and purple Rename | Show both when parent and name change |
| Amber Archive | Relocate to an archive |
| Pink Merge | Combine contents after conflict review |
| Orange Conflict | A blocked operation stays in place |
| Red strikethrough | Reserved for removal, never a move or merge |

Label the directly affected item once on each side. Direct changes use semibold text. Inherited items stay neutral unless Colour descendants is enabled. A file targeted individually gets its own label.

Select either changed name to pin a single Current-to-Proposed arrow and inspect both full paths. Select it again, click empty space or press Escape to clear. A badge opens Review. A new folder has no source connector. Previous, Next and minimap markers reveal operations inside collapsed branches. Changes only hides unchanged and inherited rows. Desktop Diff includes unaffected scan entries by default. Counts on context folders cover operations in that aligned branch.

## Settings and plan exchange

Plan opens by default. Select one or more directories or a recent scan, set preferences, choose a generation method and validate. Quick plan sends the current filtered metadata and planning instructions to the saved provider immediately. Charges may apply. Estimates use roughly four characters per token and indicative standard input prices for three recognised OpenAI models. They exclude output and reasoning.

Connected AI and external packages share planning guidance. The external path supports copying text, Markdown, JSON and ZIP. Paste or import the returned plan against the same snapshot. The demo uses a fixed sample and offers Try example. Resolve conflicting targets locally. The Validate page summarises actions before replacing a review. Review decisions always start pending.

Page changes preserve the in-memory draft and current review. A successful new scan starts a new draft. Settings stores general preferences, planning defaults and named profiles in local browser storage. Profiles can include private context and exclusions. No API credentials are included. Desktop keys remain in Windows Credential Manager. Settings controls change defaults for future scans. Apply Saved defaults in Preferences to use them now.

## Acceptance walkthrough

1. Open Review. Check Letter Templates against People / Letters. People has New, both endpoints have Move and Rename, and descendants have no repeated badges.
2. Check Admin.docx under Interview Guides at desktop and narrow widths. Both names should start on the same baseline. Wrap a long label above them and collapse the parent from either side.
3. Approve, return and edit the path. Verify Pending. Test Escape and an invalid destination.
4. Try both Checklists collision options and inspect the retained source and renamed copy in Diff.
5. In Plan → Generate → External assistant try the example and replace the review. Verify four pending changes. An incorrect snapshot ID must fail before replacement.

The DOM tests cover key behaviours. Pixel alignment, browser focus, file downloads and desktop keyboard accessibility still need manual or browser testing.
