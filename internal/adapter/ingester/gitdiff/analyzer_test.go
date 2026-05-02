package gitdiff_test

import (
	"context"
	"testing"

	"github.com/vardotech/sentinel/internal/adapter/ingester/gitdiff"
	"github.com/vardotech/sentinel/internal/domain"
)

const fixtureDiff = `diff --git a/src/components/Form.tsx b/src/components/Form.tsx
index abc1234..def5678 100644
--- a/src/components/Form.tsx
+++ b/src/components/Form.tsx
@@ -1,5 +1,10 @@
 import React from 'react';
+import { useForm } from 'react-hook-form';
+import { zodResolver } from '@hookform/resolvers/zod';
 
 export function Form() {
-  return <form></form>;
+  const { register, handleSubmit } = useForm({
+    resolver: zodResolver(schema),
+  });
+  return <form onSubmit={handleSubmit(onSubmit)}></form>;
 }
diff --git a/src/hooks/useFormValidation.ts b/src/hooks/useFormValidation.ts
new file mode 100644
index 0000000..abc1234
--- /dev/null
+++ b/src/hooks/useFormValidation.ts
@@ -0,0 +1,15 @@
+import { z } from 'zod';
+
+export const schema = z.object({
+  name: z.string().min(1),
+  email: z.string().email(),
+});
+
+export type FormData = z.infer<typeof schema>;
+
+export function useFormValidation() {
+  return {
+    schema,
+    validate: (data: unknown) => schema.safeParse(data),
+  };
+}
diff --git a/src/old-util.ts b/src/utils/helper.ts
similarity index 85%
rename from src/old-util.ts
rename to src/utils/helper.ts
index abc1234..def5678 100644
--- a/src/old-util.ts
+++ b/src/utils/helper.ts
@@ -1,3 +1,4 @@
 export function helper() {
+  console.log('moved');
   return true;
 }
diff --git a/removed.txt b/removed.txt
deleted file mode 100644
index abc1234..0000000
--- a/removed.txt
+++ /dev/null
@@ -1,3 +0,0 @@
-line 1
-line 2
-line 3
`

const fixtureStat = ` src/components/Form.tsx          | 10 +++++++---
 src/hooks/useFormValidation.ts   | 15 +++++++++++++++
 src/utils/helper.ts              |  4 +++-
 removed.txt                      |  3 ---
 4 files changed, 25 insertions(+), 7 deletions(-)
`

func TestAnalyzer_Ingest(t *testing.T) {
	analyzer := gitdiff.New()
	ctx := context.Background()

	actions, err := analyzer.Ingest(ctx, domain.GitDiffInput{
		DiffText: fixtureDiff,
		StatText: fixtureStat,
		FromRef:  "abc123",
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	if len(actions) != 4 {
		t.Fatalf("expected 4 actions, got %d", len(actions))
	}

	// Check Form.tsx (modified)
	form := findByTarget(actions, "src/components/Form.tsx")
	if form == nil {
		t.Fatal("missing Form.tsx action")
	}
	if form.ActionType != domain.ActionEditFile {
		t.Errorf("Form.tsx: expected edit_file, got %s", form.ActionType)
	}
	if form.Parameters["additions"].(int) != 6 {
		t.Errorf("Form.tsx additions: got %v, want 6", form.Parameters["additions"])
	}
	if form.Parameters["deletions"].(int) != 1 {
		t.Errorf("Form.tsx deletions: got %v, want 1", form.Parameters["deletions"])
	}

	// Check useFormValidation.ts (new file)
	hook := findByTarget(actions, "src/hooks/useFormValidation.ts")
	if hook == nil {
		t.Fatal("missing useFormValidation.ts action")
	}
	if hook.ActionType != domain.ActionWriteFile {
		t.Errorf("useFormValidation.ts: expected write_file, got %s", hook.ActionType)
	}
	if hook.Parameters["additions"].(int) != 15 {
		t.Errorf("useFormValidation.ts additions: got %v, want 15", hook.Parameters["additions"])
	}

	// Check rename
	renamed := findByTarget(actions, "src/utils/helper.ts")
	if renamed == nil {
		t.Fatal("missing helper.ts action")
	}
	if renamed.ActionType != domain.ActionMoveFile {
		t.Errorf("helper.ts: expected move_file, got %s", renamed.ActionType)
	}
	if renamed.Parameters["old_path"] != "src/old-util.ts" {
		t.Errorf("helper.ts old_path: got %v", renamed.Parameters["old_path"])
	}

	// Check deleted file
	removed := findByTarget(actions, "removed.txt")
	if removed == nil {
		t.Fatal("missing removed.txt action")
	}
	if removed.ActionType != domain.ActionDeleteFile {
		t.Errorf("removed.txt: expected delete_file, got %s", removed.ActionType)
	}
}

func TestAnalyzer_EmptyDiff(t *testing.T) {
	analyzer := gitdiff.New()
	actions, err := analyzer.Ingest(context.Background(), domain.GitDiffInput{})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if len(actions) != 0 {
		t.Errorf("expected 0 actions for empty diff, got %d", len(actions))
	}
}

func TestAnalyzer_WrongInputType(t *testing.T) {
	analyzer := gitdiff.New()
	_, err := analyzer.Ingest(context.Background(), domain.LockfileInput{})
	if err == nil {
		t.Fatal("expected error for wrong input type")
	}
}

func TestAnalyzer_AllActionsHaveSource(t *testing.T) {
	analyzer := gitdiff.New()
	actions, _ := analyzer.Ingest(context.Background(), domain.GitDiffInput{DiffText: fixtureDiff})
	for _, a := range actions {
		if a.Source != domain.SourceGitDiff {
			t.Errorf("action %s has source %s, want git_diff", a.Target, a.Source)
		}
		if a.ID == "" {
			t.Errorf("action %s has empty ID", a.Target)
		}
	}
}

func findByTarget(actions []domain.ActionRequest, target string) *domain.ActionRequest {
	for i := range actions {
		if actions[i].Target == target {
			return &actions[i]
		}
	}
	return nil
}
