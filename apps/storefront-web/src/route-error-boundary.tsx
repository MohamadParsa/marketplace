import { Component, type ReactNode } from "react";

type Props = { children: ReactNode; resetKey: string };
type State = { failed: boolean };

export class RouteErrorBoundary extends Component<Props, State> {
  state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  componentDidUpdate(previous: Props) {
    if (this.state.failed && previous.resetKey !== this.props.resetKey) {
      this.setState({ failed: false });
    }
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <main className="sf-initial" role="alert">
        <article>
          <h1>بارگیری صفحه انجام نشد.</h1>
          <p>ارتباط اینترنت را بررسی کنید و صفحه را دوباره بارگیری کنید.</p>
          <button type="button" className="lh-primary" onClick={() => location.reload()}>
            تلاش دوباره
          </button>
          <p><a href="/">بازگشت به صفحهٔ اصلی</a></p>
        </article>
      </main>
    );
  }
}
