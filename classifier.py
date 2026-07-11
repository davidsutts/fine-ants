import argparse
import json
import sys

import joblib
import pandas as pd


def predict_batch(model, data_list, threshold):
    if not data_list:
        return

    df = pd.DataFrame(data_list)
    # Ensure columns match your training: 'Description' and 'Amount'
    probas = model.predict_proba(df)
    class_names = model.classes_

    for i, proba in enumerate(probas):
        max_proba = proba.max()
        if max_proba >= threshold:
            print(class_names[proba.argmax()])
        else:
            print("")  # Output blank for low confidence


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("-d", "--description")
    parser.add_argument("-a", "--amount", type=float)
    parser.add_argument("-t", "--threshold", type=float, default=0.80)
    args = parser.parse_args()

    model = joblib.load("transaction_classifier.pkl")

    # Check if we are receiving piped input (stdin)
    if not sys.stdin.isatty():
        batch = []
        for line in sys.stdin:
            # Expecting CSV format: Description,Amount
            parts = line.strip().split(",")
            if len(parts) == 2:
                batch.append({"Description": parts[0], "Amount": float(parts[1])})

        predict_batch(model, batch, args.threshold)

    # Otherwise, fall back to single CLI flags
    elif args.description and args.amount is not None:
        predict_batch(
            model,
            [{"Description": args.description, "Amount": args.amount}],
            args.threshold,
        )


if __name__ == "__main__":
    main()
