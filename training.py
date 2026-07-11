# %% Imports.
import numpy as np
import pandas as pd
from sklearn.compose import ColumnTransformer
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import accuracy_score
from sklearn.model_selection import GridSearchCV, train_test_split
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import StandardScaler

# %% Load Labelled data.
raw = pd.DataFrame(pd.read_csv("labelled.csv"))
raw.columns

# %% Remove Date Column
filtered = raw.drop(columns=["Date"])

# %% Remove unlabelled data
filtered = filtered.dropna()

# %% Get X and y
X = filtered.loc[:, ["Description", "Amount"]]
y = filtered.loc[:, "Label"]

# %% Create Pipeline
clf_pipeline = Pipeline(
    steps=[
        (
            "preprocessor",
            ColumnTransformer(
                transformers=[
                    (
                        "text",
                        TfidfVectorizer(ngram_range=(1, 2)),
                        "Description",
                    ),
                    ("num", StandardScaler(), ["Amount"]),
                ]
            ),
        ),
        (
            "classifier",
            LogisticRegression(
                random_state=123,
                max_iter=5000,
                class_weight="balanced",
            ),
        ),
    ]
)

# %% Define Hyperparameter Grid
param_grid = {
    "classifier__C": [100, 10000, 100000, 1000000, np.inf],
    "classifier__solver": ["sag", "saga"],
}

# %% Run Grid Search with CV adjustment
# Lowering cv to 3 because your smallest class only has 3 members
grid = GridSearchCV(clf_pipeline, param_grid, cv=3, verbose=1, n_jobs=-1, refit=True)

# 1. Split data into training and testing sets
X_train, X_test, y_train, y_test = train_test_split(
    X, y, test_size=0.2, random_state=123, stratify=y
)

# 2. Run your grid search on the TRAINING set only
grid.fit(X_train, y_train)


print(f"Best Cross-Validation Score: {grid.best_score_:.4f}")
print(f"Best Model params: {grid.best_params_}")

# The best model is now stored in grid.best_estimator_
best_model = grid.best_estimator_
# %% Evaluate the model on the test set.
probas = grid.predict_proba(X_test)

max_probas = probas.max(axis=1)
predicted_indices = probas.argmax(axis=1)

threshold = 0.85

# 3. Create a mask for transactions that pass the threshold
confident_mask = max_probas >= threshold

# 4. Filter your predictions and actual labels
class_names = grid.classes_
predicted_labels = class_names[predicted_indices[confident_mask]]
actual_labels_at_threshold = y_test[confident_mask]

# --- SCORING ---

coverage = np.mean(confident_mask)
accuracy = accuracy_score(actual_labels_at_threshold, predicted_labels)

print(
    f"Coverage: {coverage:.1%} (Model classified {sum(confident_mask)} out of {len(y_test)} transactions)"
)
print(f"Precision at Threshold: {accuracy:.1%}")
# %% Save the model
import joblib

# 'grid' is your trained GridSearchCV or Pipeline object
joblib.dump(grid, "transaction_classifier.pkl")
print("Model saved successfully!")
