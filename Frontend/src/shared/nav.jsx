// Tiny client-side navigation, so pages change without a full reload and
// the browser's back button keeps working. Workspace listens for "popstate".

/** Go to a path inside the app (adds a history entry and re-renders). */
export function navigate(path) {
  history.pushState(null, "", path);
  window.dispatchEvent(new PopStateEvent("popstate"));
  window.scrollTo(0, 0);
}

/** A normal <a> that navigates in-app; ctrl/cmd-click still opens a new tab. */
export function Link({ href, ...props }) {
  function onClick(event) {
    const plain =
      event.button === 0 &&
      !(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey);
    if (event.defaultPrevented || !plain) return;
    event.preventDefault();
    navigate(href);
  }
  return <a href={href} onClick={onClick} {...props} />;
}
