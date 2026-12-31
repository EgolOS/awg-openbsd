# Release pin index

Cumulative index of shipped releases. One row per tag; a published row is never
rewritten (corrections go in the next release's notes). `docs/RELEASE-NOTES-<tag>.md`
§"Acceptance pins" remains the authority for the gates of that release.

| tag | release commit | tree | archive sha256 (and byte size) | source pin | evidence directory |
|---|---|---|---|---|---|
| v0.6.5 | f70102e63faffc22de12ae8f461bcf7a78d815d3 | 4640b93536a3597945c01766f0a0ea1ef66a30ef | b0f168b8d47911fca199f8cc1202ee8a37c11c8e31b1908d3b709cb8df915511 (6614323 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.5/PIN.txt (not shipped) |
| v0.6.4 | ecf03b6e07946634798fd9a364a82d4a2c5278e2 | e7e97dd502c4ea31f42ece7e27548d25d352cc21 | 7e68756e9b8c2ec226b10882b7f1055f92cf17208a5080eb253324ab44e2bd55 (6576015 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.4/PIN.txt (not shipped) |
| v0.6.3 | 448a949329408d24523eede872ee4074036c73f0 | 4a4b382cb24afa9ed796c48068189bb22334f1c6 | 3d48d99e8c4443341d381b240292c66a730cc4ed0a8a00c188ef5a0c8cdc8499 (6567420 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.3/PIN.txt (not shipped) |
| v0.6.2.1 | fb9e4d912914ec39c51710dd307593d7d90ad40d | 71e4223eeafd8e107a537cc56c0a10da4d7f71ec | 646aae2c9f586355342edc52607e17949ce690d60c886befc00db8495e8b08da (6558155 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.2.1/PIN.txt (not shipped) |
| v0.6.2 | 944e930d6d567cef976ea12687d008aae9ed670e | 1e05124490a372e58faa7c18e3d9f44d95ad3b46 | 0bb4048e90db3f264f799880feedd1e98f0e257102577792eff13b96a900b005 (5061218 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.2/PIN.txt (not shipped) |
| v0.6.1 | 817bddc2f4e8160bc168aed3883b48ea5048b431 | 225870556b6c29f98247fea6a713225ef7c45217 | bc0f8cbfc524fe31d733b607fece6f738f94380ee213e91351683725d8e2cd9c (4978603 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.1/PIN.txt (not shipped) |
| v0.6.0 — history; tag not published in this repository | b485422916f62a18f95989fbb291adb25aa46b09 | d036f31a6c1d4b52171710ed5732cd46d77bcbec | 51d0ba29c31a8416be1af2dd25fc2992a6200aeb6b71ad754729d1ba19071dee (5713626 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.6.0/PIN.txt (not shipped) |
| v0.5.1 — history; tag not published in this repository | 29670845ade4b820b8dc70d9076039f490b1513c | 506bd561464cd9d691e2637f0ecef8cf428d77f5 | 9de84dbe25c2a7ebddf9500c01221ece66db0886ac9898fcffaa1657f25b3c1b (843996 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.5.1/PIN.txt (not shipped) |
| v0.5.0 — history; tag not published in this repository | 21554c6b2a4659f6770e60d2f4fdff2d7b96e4a5 | 40acb3ca567d9a420aa46b973468c4c9ce24628e | 1382f3b41752bc829048ea13f8882e939a4b726b1e8a5b864d52fed141cd6da3 (841902 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.5.0/PIN.txt (not shipped) |
| v0.5.0-rc1 — history; tag not published in this repository | 0422041c963188f8fc22b4f46047a98bdbc1b537 | 2a456e4db8c90ebe3eebb9f324785f5ce762cbc1 | eb50b7457931c5c6ac59574cd38a82846cfe20a2b73dc093ababb9673b8b505a (835205 bytes) | 82c03b74c9ba1fd1ae39347618f4bfb9848a1ca8 | evidence/release/v0.5.0-rc1/PIN.txt (not shipped) |
| v0.5.0-rc2 — history; tag not published in this repository | 8a760d18a3a87cdb8a33c701d74988c562813bab | 3c32ae57c682d8dc98a58b7b0e512b2cfb90be90 | d131814896769d72b00472f448a623d7238a31c9540c225a1417cf1ddbb3303b (871077 bytes) | 79f9ad38ddb340698c6ac8e51a133eccb2751b4d | evidence/release/v0.5.0-rc2/PIN.txt (not shipped) |

Rows are added at tag time. A published row is never rewritten; corrections appear
in the next release's notes. `docs/RELEASE-NOTES-<tag>.md` §"Acceptance pins"
remains the authority for the gates of that release.

`v0.6.4` follows the same pattern: it was tagged at its release commit and its
row was added by the post-tag pin commit. `v0.6.3` was tagged at its release
commit and its row added post-tag; `v0.6.2.1` was tagged at the release
commit in its row; by design that row was
added by the commit after the tag, because the archive is built from the tagged
tree and cannot describe itself. The same holds for `v0.6.2` and `v0.6.1`:
each tag was created at its release commit and its row added post-tag.

The rc1 and rc2 rows above record the digests of tarballs built on their own
day, before the 2026-12-09 identity and content scrubs. Those commits were
renumbered and their trees rewritten in the same pass, so extracting them
today does not reproduce those digests: the rows are kept as history, not as a
claim one can re-run.

`v0.6.5` was tagged at its release commit and its row was added by the post-tag
pin commit (this tree): the archive is built from the tagged tree and cannot
describe itself.

`v0.6.5` is the published tag after the 2026-12-31 public history reset. The
earlier public tags (`v0.6.1`, `v0.6.2`, `v0.6.2.1`, `v0.6.3`, `v0.6.4`) were
removed from the repository and their GitHub releases withdrawn, so their rows
above are kept as history and are not check-out-able. The `v0.6.0`, `v0.5.1`,
`v0.5.0` and `v0.5.0-rc*` rows record the private development history and are
not tags a reader can check out either. The older notes and rows are kept
because they record what was measured, not because they can be installed from
here.
