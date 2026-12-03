/* Vendored RED-control input for tools/tests/test_junk_torn_snapshot.py.
 *
 * awg_send_junk() exactly as it stood in the cycle base commit
 * ec16a751ff5c69bbc8a4a731ffbee5ffb7f61801 ("release: v0.2.1-rc1 — experimental AmneziaWG for
 * OpenBSD 8.0"), src/if_awg.c line 1781 of that blob. Verbatim copy:
 * no edits, so the torn-read control compiles the pre-patch arithmetic
 * (guard re-reads jc/jmin/jmax, loop body re-reads jmin/jmax).
 *
 * Why it is vendored: the published repository (EgolOS/awg-openbsd) does
 * not carry that commit — its history starts later — so the test cannot
 * `git show` it. When the object IS reachable (a full cycle clone) the
 * test compares this file against it, so the fixture cannot drift.
 */
void
awg_send_junk(struct awg_softc *sc, struct awg_peer *peer)
{
	struct awg_endpoint	endpoint;
	uint8_t			buf[1500];
	uint16_t		pktlen;
	int			i;

	if (sc->sc_awg_jc == 0 || sc->sc_awg_jmin == 0 ||
	    sc->sc_awg_jmax < sc->sc_awg_jmin ||
	    sc->sc_awg_jmax > sizeof(buf))
		return;

	awg_peer_get_endpoint(peer, &endpoint);
	for (i = 0; i < sc->sc_awg_jc; i++) {
		if (sc->sc_awg_jmin == sc->sc_awg_jmax)
			pktlen = sc->sc_awg_jmin;
		else
			pktlen = sc->sc_awg_jmin + (uint16_t)
			    arc4random_uniform(sc->sc_awg_jmax - sc->sc_awg_jmin + 1);
		arc4random_buf(buf, pktlen);
		awg_send_buf(sc, &endpoint, buf, pktlen);
	}
}
