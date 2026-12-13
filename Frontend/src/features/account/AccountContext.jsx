import { createContext, useContext, useEffect, useMemo, useState } from "react";
import { useAccountApi } from "./api.js";

const AccountContext = createContext({ user: null, setUser: () => {}, error: "" });

/** The signed-in person's profile, loaded once and shared by the menu and pages. */
export function AccountProvider({ token, signOut, children }) {
  const api = useAccountApi(token, signOut);
  const [user, setUser] = useState(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    api
      .me(controller.signal)
      .then((me) => {
        setUser(me);
        setError("");
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [api]);

  const value = useMemo(() => ({ user, setUser, error }), [user, error]);
  return <AccountContext.Provider value={value}>{children}</AccountContext.Provider>;
}

/** { user, setUser, error }: user is null until the profile has loaded. */
export function useAccount() {
  return useContext(AccountContext);
}
