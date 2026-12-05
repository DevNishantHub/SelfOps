import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// Unmount whatever a test rendered so tests cannot see each other's pages.
afterEach(cleanup);
