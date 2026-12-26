// Reloads the page when the build server reports that a build has completed.
// EventSource reconnects by itself if the server restarts or goes away.
(function() {
  var url = "/live_reload";

  console.log(`Connecting to build server: ${url}`);
  var source = new EventSource(url);

  source.onopen = function() {
    console.log("Connected to build server");
  };

  source.addEventListener("build_complete", function() {
    console.log("Reloading page after receiving build_complete");
    source.close();
    location.reload();
  });
})();
