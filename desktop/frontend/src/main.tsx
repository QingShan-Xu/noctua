import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { PersistQueryClientProvider } from "@tanstack/react-query-persist-client";
import "./index.css";
import App from "./App";
import {
  NOCTUA_CACHE_BUSTER,
  NOCTUA_PERSIST_MAX_AGE,
  noctuaPersister,
  queryClient,
  shouldDehydrateNoctuaQuery,
} from "./lib/queryClient";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <PersistQueryClientProvider
      client={queryClient}
      persistOptions={{
        persister: noctuaPersister,
        maxAge: NOCTUA_PERSIST_MAX_AGE,
        buster: NOCTUA_CACHE_BUSTER,
        dehydrateOptions: {
          shouldDehydrateQuery: shouldDehydrateNoctuaQuery,
        },
      }}
    >
      <App />
    </PersistQueryClientProvider>
  </StrictMode>,
);
