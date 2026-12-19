package ssearch

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"
)

// Rerank candidates let a rerank search skip retrieving the chunks it scores.
// A fast search already retrieves them (rerank mode's subqueries are the same
// as fast mode's, only shorter), so its response lists them, and the browser
// sends the list back when it asks for a rerank of the same search.
//
// The list is signed because CloudFront caches search responses keyed on only
// the q, types, and mode parameters. Unsigned, anyone could request a rerank
// of arbitrary chunks and have CloudFront serve the result to everyone making
// the same search. With a signature, a rerank either scores exactly what a
// fast search of the same query and types would have it score, or falls back
// to retrieving candidates itself, and both give the same results.
//
// A token is the chunk IDs joined by commas, then a dot and the signature.
// Chunk IDs never contain either.

// maxCandidateIDChars caps the length of a chunk ID in a token.
const maxCandidateIDChars = 200

// candidateKey is the key candidates are signed with. It's derived from the
// Turbopuffer API key, which is already a secret the search API has, so that
// no new one needs to be configured.
func (s *Searcher) candidateKey() []byte {
	sum := sha256.Sum256([]byte("sorg search rerank candidates\x00" + s.Client.APIKey))
	return sum[:]
}

// rerankCandidates returns the chunks a rerank of params would score: the
// union of each signal's top rerankCandidatesPerSubquery results from a fast
// search's response.
func rerankCandidates(params *SearchParams, signalsResp *QueryResponse) []string {
	var ids []string
	for i := range signals(params) {
		if i >= len(signalsResp.Results) {
			break
		}
		rows := signalsResp.Results[i].Rows
		for _, row := range rows[:min(len(rows), rerankCandidatesPerSubquery)] {
			if id := row.ID(); id != "" && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// candidateSignature signs ids for the query and types they were retrieved
// for.
func candidateSignature(key []byte, params *SearchParams, ids string) string {
	types := slices.Clone(params.Types)
	slices.Sort(types)

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("v1\x00" + params.Query + "\x00" + strings.Join(types, ",") + "\x00" + ids))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

// signCandidates makes a token from ids, or returns "" if there are none.
func signCandidates(key []byte, params *SearchParams, ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	joined := strings.Join(ids, ",")
	return joined + "." + candidateSignature(key, params, joined)
}

// verifyCandidates returns the chunk IDs in token if it was signed for
// params's query and types, and nil otherwise.
func verifyCandidates(key []byte, params *SearchParams, token string) []string {
	dot := strings.LastIndex(token, ".")
	if dot <= 0 {
		return nil
	}
	joined, sig := token[:dot], token[dot+1:]
	if !hmac.Equal([]byte(sig), []byte(candidateSignature(key, params, joined))) {
		return nil
	}

	ids := strings.Split(joined, ",")
	if len(ids) > maxRerankCandidates {
		return nil
	}
	for _, id := range ids {
		if id == "" || len(id) > maxCandidateIDChars {
			return nil
		}
	}
	return ids
}
