import "./legal.css";

export function LegalLinks() {
  return (
    <nav className="legal-links" aria-label="Legal">
      <a href="/privacy">Privacy Policy</a>
      <a href="/terms">Terms of Service</a>
    </nav>
  );
}

function PrivacyPolicy() {
  return (
    <>
      <p>SelfOps is an invite-only app for tracking personal finances, tasks, and habits.</p>
      <h2>Google sign-in</h2>
      <p>
        When you sign in, SelfOps verifies the identity token from Google and uses your verified
        email address and Google account identifier to check access and link your sign-in to your
        SelfOps account. SelfOps stores those identifiers, your display name, account status, and
        sign-in timestamp. SelfOps sign-in uses basic identity information and does not request
        access to Gmail messages, Google Drive files, or your Google password.
      </p>
      <h2>App data and storage</h2>
      <p>
        SelfOps stores the profile details, tasks, habits, and financial records you enter so you
        can access them when you sign in again. Vercel hosts the website, Render runs the API, and
        Supabase hosts the database. The browser uses tab session storage for your sign-in token and
        recent chat history. The API records operational information such as request paths,
        timestamps, and response status codes.
      </p>
      <h2>Chat Agent</h2>
      <p>
        If you use the Chat Agent, your messages, recent conversation context, and relevant task or
        financial details may be sent to Google Gemini to answer your request. Google processes this
        information under its <a href="https://ai.google.dev/gemini-api/terms">Gemini API terms</a>.
        Use the regular task and finance forms for information you prefer to keep out of chat.
      </p>
      <h2>Access, retention, and deletion</h2>
      <p>
        Your workspace administrator manages invitations and account access. SelfOps keeps saved
        records while your account exists unless you delete them through the app. Closing a browser
        tab clears that tab’s session storage. To ask about your information, request a correction,
        or request deletion of your account and saved records, contact the SelfOps administrator who
        invited you.
      </p>
    </>
  );
}

function TermsOfService() {
  return (
    <>
      <p>
        These terms apply when you use SelfOps to organize your personal finances, tasks, and
        habits. By using SelfOps, you agree to these terms.
      </p>
      <h2>Your account</h2>
      <p>
        Access is by invitation. Use your own invited Google account, keep it secure, and contact
        your workspace administrator if you suspect someone else has accessed it.
      </p>
      <h2>Acceptable use</h2>
      <p>
        Enter only information you have permission to use. Do not attempt to access someone else’s
        records, bypass access controls, or disrupt the service.
      </p>
      <h2>Records and Chat Agent</h2>
      <p>
        SelfOps is a personal tracking tool and does not provide financial advice. The Chat Agent
        can make mistakes and may change records in response to your requests. Review important
        entries and confirm amounts against your original records.
      </p>
      <h2>Availability and account closure</h2>
      <p>
        Features and availability may change. Your workspace administrator can disable access or
        remove an account. Keep a copy of records you need before requesting account removal. For
        questions about these terms or your access, contact the SelfOps administrator who invited
        you.
      </p>
    </>
  );
}

export default function LegalPage({ privacy }) {
  return (
    <div className="poster-home">
      <header className="poster-nav">
        <a href="/">
          <img width="132" src="/selfops-logo.svg" alt="SelfOps home" />
        </a>
        <a className="poster-login" href="/login">
          Sign in
        </a>
      </header>
      <main className="legal-page">
        <h1>{privacy ? "Privacy Policy" : "Terms of Service"}</h1>
        <p>Effective December 13, 2026</p>
        {privacy ? <PrivacyPolicy /> : <TermsOfService />}
      </main>
      <LegalLinks />
    </div>
  );
}
