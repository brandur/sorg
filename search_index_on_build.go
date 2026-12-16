package main

import (
	"time"

	"golang.org/x/xerrors"

	"github.com/brandur/sorg/modules/ssearch"
)

// Indexing on build keeps a development namespace in sync with local content
// while `sorg loop` runs, so that local search reflects what's being written,
// and that local search code is always run against an index produced by the
// same code. It's enabled with SEARCH_INDEX_ON_BUILD, which `make dev` sets
// along with a development TURBOPUFFER_NAMESPACE. See docs/search.md.
//
// The production namespace is only ever indexed by CI. Indexing makes a
// namespace match local documents exactly, so indexing production from a
// checkout would publish unreleased edits to live search, or delete newer
// content if the checkout were behind.

// searchIndexDebounce is how long to wait after a build before indexing, so
// that a burst of saves produces one index run instead of many.
const searchIndexDebounce = 2 * time.Second

// searchIndexTrigger receives a value each time the build writes new search
// documents. It's buffered with room for one value so that builds never block
// on indexing, and triggers that arrive while an index run is in progress
// collapse into one follow-up run. It's nil unless indexing on build is
// enabled.
var searchIndexTrigger chan struct{}

// checkSearchIndexOnBuild returns an error if indexing on build can't run with
// the given configuration.
func checkSearchIndexOnBuild(namespace, apiKey string) error {
	if namespace == ssearch.DefaultNamespace {
		return xerrors.Errorf("refusing to index production namespace %q on build; set TURBOPUFFER_NAMESPACE to a development namespace (`make dev` does this)", namespace)
	}
	if apiKey == "" {
		return xerrors.New("TURBOPUFFER_API_KEY (with write access) must be set")
	}
	return nil
}

// startSearchIndexOnBuild starts a goroutine that indexes search documents
// into the configured namespace whenever the build writes them.
func startSearchIndexOnBuild() {
	log := getLog()

	if err := checkSearchIndexOnBuild(conf.TurbopufferNamespace, conf.TurbopufferAPIKey); err != nil {
		log.Errorf("Search index on build disabled: %v", err)
		return
	}

	log.Infof("Indexing search documents into %q after builds", conf.TurbopufferNamespace)

	searchIndexTrigger = make(chan struct{}, 1)
	go func() {
		for range searchIndexTrigger {
			time.Sleep(searchIndexDebounce)

			// Fold in a trigger from a build that finished during the wait.
			select {
			case <-searchIndexTrigger:
			default:
			}

			if err := searchIndex(false); err != nil {
				log.Errorf("Error indexing search documents: %v", err)
			}
		}
	}()
}

// triggerSearchIndex requests an index run if indexing on build is enabled.
// It never blocks.
func triggerSearchIndex() {
	if searchIndexTrigger == nil {
		return
	}
	select {
	case searchIndexTrigger <- struct{}{}:
	default:
	}
}
