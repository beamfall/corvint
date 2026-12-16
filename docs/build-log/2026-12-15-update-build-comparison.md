# Core release comparison and Tasks inventory access

V1-5708 and V1-5615, experimental operator updater. On Darwin arm64 the installed build 220
reported a pending update to v1.0.0-rc.3 that apply refused. The tag omits the build number.
The official Core release entry identifies build 204 and its platform archive digest matches
SHA256SUMS. A live check from this change reported LOCAL_NEWER. The installed binary stayed
in place. Apply still verifies the candidate independently and refuses downgrades.

The Tasks repository returned HTTP 404 anonymously. A read with GitHub credentials returned
zero published releases. Neither establishes currency for installed build 149. The updater
now distinguishes the access problem from an empty inventory.

Independent review of the code, tests and spec found no blockers. The default toolchain
was Go 1.27.5, so the Windows vet version guard refused it. Verification uses the repository's
Go 1.27.4 pin. This change makes no release or publisher identity claim.
