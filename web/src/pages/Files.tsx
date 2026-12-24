import { Alert, Anchor, Center, Loader, Stack, Text } from "@mantine/core";
import { Link, useParams } from "react-router";
import { ApiError, errorMessage } from "../api/client";
import { useFileListing } from "../api/files";
import { FileBrowser } from "../components/files/FileBrowser";
import { FileViewer } from "../components/files/FileViewer";

/** The bag's ordinary files: /files/<folder>/<file>. */
export function FilesPage() {
  const path = (useParams()["*"] ?? "").split("/").filter(Boolean).join("/");
  const { data, error, isLoading } = useFileListing(path);
  if (isLoading) {
    return (
      <Center style={{ flex: 1 }}>
        <Loader />
      </Center>
    );
  }
  const missing = error instanceof ApiError && error.status === 404;
  const file = data?.node && !data.node.dir;
  // An open file stays when it can no longer be found: its editor may hold
  // text that is not saved anywhere else.
  if (error && !file) {
    return (
      <Stack p="md" maw={720}>
        <Alert color={missing ? "yellow" : "red"} title={missing ? "Nothing here" : "Could not open this"}>
          {missing ? `There is no file or folder at “${path}”. It may have been moved, renamed or deleted.` : errorMessage(error)}{" "}
          <Anchor component={Link} to="/files">
            Go to Files
          </Anchor>
        </Alert>
      </Stack>
    );
  }
  if (!data) return null;
  return (
    <>
      {error && (
        <Alert color="orange" py={6} px="md" radius={0}>
          <Text size="sm">
            {missing
              ? "This file was renamed, moved or deleted elsewhere. What you see is its last version here; while editing, “Save as copy…” keeps your text in a new file."
              : `Could not check this file for changes: ${errorMessage(error)}`}{" "}
            <Anchor component={Link} to="/files" size="sm">
              Go to Files
            </Anchor>
          </Text>
        </Alert>
      )}
      {file ? <FileViewer key={data.node!.id} listing={data} path={path} /> : <FileBrowser listing={data} path={path} />}
    </>
  );
}
