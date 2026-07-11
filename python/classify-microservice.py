import logging
import sys

import joblib
import pandas as pd
from flask import Flask, jsonify, request

# Configure logging to output to stdout (your terminal)
logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    handlers=[logging.StreamHandler(sys.stdout)],
)
logger = logging.getLogger(__name__)

app = Flask(__name__)

# Load the pre-trained model at startup
try:
    model = joblib.load("transaction_classifier.pkl")
    print("Model loaded successfully.")
except Exception as e:
    print(f"Error loading model: {e}")
    model = None


@app.route("/classify", methods=["POST"])
def classify_transaction():
    raw_data = request.get_data(as_text=True)
    logger.info(f"FULL REQUEST BODY: {raw_data}")

    if model is None:
        return jsonify({"error": "Model not loaded on server"}), 500

    # Get JSON data from the request
    data = request.get_json()

    if not data or "description" not in data or "amount" not in data:
        return jsonify(
            {"error": "Invalid input. Expected description and amount."}
        ), 400

    try:
        input_data = pd.DataFrame(
            [{"Description": data["description"], "Amount": float(data["amount"])}]
        )

        # 1. Get probability scores for each class
        # This returns an array like [[0.1, 0.85, 0.05]]
        probabilities = model.predict_proba(input_data)

        # 2. Find the highest probability and its index
        max_confidence = probabilities.max()
        logger.info(f"Prediction confidence: {max_confidence:.2%}")

        if max_confidence < 0.80:
            logger.info("Confidence below 80%. Returning 'Unclassified'.")
            label = ""
        else:
            # 3. Get the label for the highest probability
            prediction = model.predict(input_data)
            label = str(prediction[0])

        return jsonify(
            {
                "description": data["description"],
                "amount": data["amount"],
                "label": label,
                "confidence": float(max_confidence),  # Useful for debugging!
            }
        )

    except Exception as e:
        return jsonify({"error": str(e)}), 500


if __name__ == "__main__":
    # Listen on all interfaces at port 5050
    app.run(host="0.0.0.0", port=5050)
