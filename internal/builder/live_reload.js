// Reloads the page when the build server reports that a build has completed.
// EventSource reconnects by itself if the server restarts or goes away.
//
// Only connects while the page is visible. Browsers allow just six connections
// to a host over HTTP/1.1, shared between all tabs, so if every open tab kept
// one then a seventh wouldn't load at all. A hidden page catches up when it's
// next visible: it sends the build it was loaded from, and the server answers
// immediately if there's been another since.
(function() {
  // Filled in by the server with the latest build as of this page's load.
  var url = "/live_reload?build=" + encodeURIComponent("{{BUILD_ID}}");
  var source = null;

  function connect() {
    console.log(`Connecting to build server: ${url}`);
    source = new EventSource(url);

    source.onopen = function() {
      console.log("Connected to build server");
    };

    source.addEventListener("build_complete", function() {
      console.log("Reloading page after receiving build_complete");
      disconnect();
      location.reload();
    });
  }

  function disconnect() {
    source.close();
    source = null;
  }

  function update() {
    var visible = document.visibilityState === "visible";
    if (visible && !source) {
      connect();
    } else if (!visible && source) {
      disconnect();
    }
  }

  document.addEventListener("visibilitychange", update);
  update();
})();
