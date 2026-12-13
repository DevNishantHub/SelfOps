import { useEffect } from "react";
import LegalPage from "./pages/LegalPage.jsx";
import Login from "./features/auth/Login.jsx";
import { useSession } from "./features/auth/useSession.js";
import { AccountProvider } from "./features/account/AccountContext.jsx";
import AdminPage from "./features/account/AdminPage.jsx";
import ProfilePage from "./features/account/ProfilePage.jsx";
import SettingsPage from "./features/account/SettingsPage.jsx";
import ChatPage from "./features/chat/ChatPage.jsx";
import AccountsPage from "./features/fintrack/accounts/AccountsPage.jsx";
import BudgetsPage from "./features/fintrack/budgets/BudgetsPage.jsx";
import CategoriesPage from "./features/fintrack/categories/CategoriesPage.jsx";
import FinDashboard from "./features/fintrack/dashboard/FinDashboard.jsx";
import ExpensesPage from "./features/fintrack/expenses/ExpensesPage.jsx";
import IncomePage from "./features/fintrack/income/IncomePage.jsx";
import OtherIncomePage from "./features/fintrack/income/OtherIncomePage.jsx";
import RefundsPage from "./features/fintrack/income/RefundsPage.jsx";
import ReturnsPage from "./features/fintrack/income/ReturnsPage.jsx";
import HoldingsPage from "./features/fintrack/investments/HoldingsPage.jsx";
import InvestmentsPage from "./features/fintrack/investments/InvestmentsPage.jsx";
import RecurringPage from "./features/fintrack/recurring/RecurringPage.jsx";
import SavingsPage from "./features/fintrack/savings/SavingsPage.jsx";
import SourcesPage from "./features/fintrack/sources/SourcesPage.jsx";
import TransfersPage from "./features/fintrack/transfers/TransfersPage.jsx";
import Calendar from "./features/habtrack/calendar/Calendar.jsx";
import AppShell from "./features/habtrack/layout/AppShell.jsx";
import DashboardPage from "./features/habtrack/overview/DashboardPage.jsx";
import TaskForm from "./features/habtrack/tasks/TaskForm.jsx";
import TasksPage from "./features/habtrack/tasks/TasksPage.jsx";
import HomePage from "./pages/home/HomePage.jsx";
import NotFound from "./pages/NotFound.jsx";
import ErrorBoundary from "./shared/ErrorBoundary.jsx";
import { matchRoute, navigate, useDocumentTitle, useLocation } from "./shared/router.jsx";
import "./shared/workspace.css";
import "./shared/poster.css";

const TITLES = {
  privacy: "Privacy Policy",
  terms: "Terms of Service",
  home: "",
  login: "Sign in",
  dashboard: "Dashboard",
  tasks: "Tasks",
  "task-new": "New task",
  "task-edit": "Edit task",
  calendar: "Calendar",
  chat: "Chat Agent",
  profile: "Profile",
  settings: "Settings",
  admin: "Manage users",
  fintrack: "FinTrack",
  "fin-income": "Income",
  "fin-other-income": "Other income",
  "fin-returns": "Returns",
  "fin-refunds": "Refunds",
  "fin-expenses": "Expenses",
  "fin-holdings": "Holdings",
  "fin-investments": "Buy / sell",
  "fin-savings": "Savings",
  "fin-transfers": "Transfers",
  "fin-accounts": "Accounts",
  "fin-budgets": "Budgets",
  "fin-recurring": "Recurring",
  "fin-categories": "Categories",
  "fin-sources": "Income sources",
  "not-found": "Page not found",
};

// FinTrack pages: each takes { token, signOut }.
const FINTRACK_PAGES = {
  fintrack: FinDashboard,
  "fin-income": IncomePage,
  "fin-other-income": OtherIncomePage,
  "fin-returns": ReturnsPage,
  "fin-refunds": RefundsPage,
  "fin-expenses": ExpensesPage,
  "fin-holdings": HoldingsPage,
  "fin-investments": InvestmentsPage,
  "fin-savings": SavingsPage,
  "fin-transfers": TransfersPage,
  "fin-accounts": AccountsPage,
  "fin-budgets": BudgetsPage,
  "fin-recurring": RecurringPage,
  "fin-categories": CategoriesPage,
  "fin-sources": SourcesPage,
};

/** The page for a signed-in route. */
function AppPage({ route, token, signOut, search }) {
  const FinPage = FINTRACK_PAGES[route.name];
  if (FinPage) return <FinPage token={token} signOut={signOut} />;
  switch (route.name) {
    case "dashboard":
      return <DashboardPage token={token} signOut={signOut} />;
    case "calendar":
      return <Calendar token={token} signOut={signOut} />;
    case "chat":
      return <ChatPage token={token} signOut={signOut} />;
    case "profile":
      return <ProfilePage token={token} signOut={signOut} />;
    case "settings":
      return <SettingsPage token={token} signOut={signOut} />;
    case "admin":
      return <AdminPage token={token} signOut={signOut} />;
    case "tasks":
      return <TasksPage token={token} signOut={signOut} selectedId={route.params.id} />;
    case "task-new":
    case "task-edit":
      // Keyed so opening another task (or ?date=) starts with a fresh form.
      return (
        <TaskForm
          key={route.name + route.params.id + search}
          token={token}
          signOut={signOut}
          id={route.params.id}
        />
      );
    default:
      return <NotFound inApp />;
  }
}

export default function App() {
  const { pathname, search } = useLocation();
  const route = matchRoute(pathname);
  const { session, message, signIn, signOut } = useSession();
  useDocumentTitle(TITLES[route.name]);

  // Signed out -> /login. Signed in -> away from /login.
  const redirect =
    route.private && !session ? "/login" : route.name === "login" && session ? "/dashboard" : null;
  useEffect(() => {
    if (redirect) navigate(redirect, { replace: true });
  }, [redirect]);
  if (redirect) return null;

  let page;
  if (route.name === "home") {
    page = <HomePage />;
  } else if (route.name === "login") {
    page = <Login onLogin={signIn} message={message} />;
  } else if (route.name === "privacy" || route.name === "terms") {
    page = <LegalPage privacy={route.name === "privacy"} />;
  } else if (route.private) {
    page = (
      <div className="workspace app">
        <AccountProvider token={session.access_token} signOut={signOut}>
          <AppShell path={pathname} signOut={signOut}>
            <AppPage route={route} token={session.access_token} signOut={signOut} search={search} />
          </AppShell>
        </AccountProvider>
      </div>
    );
  } else {
    page = <NotFound />;
  }
  return <ErrorBoundary resetKey={pathname}>{page}</ErrorBoundary>;
}
