/* Kansas lead forms: resizes embedded form iframes to fit their content.
   Optional: the form works without this script, with a fixed-height iframe. */
(function () {
  if (window.__kansasEmbed) return;
  window.__kansasEmbed = true;
  window.addEventListener("message", function (e) {
    var d = e.data;
    if (!d || d.type !== "kansas-form-height" || typeof d.height !== "number") return;
    var frames = document.querySelectorAll("iframe[src*='/embed/f/']");
    for (var i = 0; i < frames.length; i++) {
      if (frames[i].contentWindow === e.source) {
        frames[i].style.height = Math.min(Math.max(d.height, 200), 5000) + "px";
      }
    }
  });
})();
