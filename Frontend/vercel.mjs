import process from "node:process";

const backend = (process.env.BACKEND_URL || "https://selfops-api-23ef.onrender.com").replace(
  /\/+$/,
  "",
);

export const config = {
  rewrites: [
    ...["auth", "account", "habtrack", "fintrack", "chat", "health"].map((prefix) => ({
      source: `/${prefix}/:path*`,
      destination: `${backend}/${prefix}/:path*`,
    })),
    { source: "/login", destination: "/index.html" },
    { source: "/privacy", destination: "/index.html" },
    { source: "/terms", destination: "/index.html" },
    { source: "/dashboard/:path*", destination: "/index.html" },
  ],
};
