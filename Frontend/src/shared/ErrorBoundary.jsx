import { Component } from "react";

/** Shows a recovery screen instead of a blank page when a component crashes. */
export default class ErrorBoundary extends Component {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidUpdate(previous) {
    // Leaving the broken page (resetKey changes) clears the error.
    if (this.state.failed && previous.resetKey !== this.props.resetKey)
      this.setState({ failed: false });
  }

  componentDidCatch(error, info) {
    console.error("SelfOps crashed:", error, info.componentStack);
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <main className="poster-recovery">
        <article role="alert">
          <h1>
            Something went wrong<span>.</span>
          </h1>
          <p>The page hit an unexpected error. Your data is safe on the server.</p>
          <button className="poster-cta" onClick={() => location.assign("/dashboard")}>
            Reload SelfOps
          </button>
        </article>
      </main>
    );
  }
}
