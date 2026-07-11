# %% imports
import argparse
import re
from datetime import datetime

import dateparser
import pandas as pd
import pdfplumber


def main():
    parser = argparse.ArgumentParser("anz_to_csv")
    parser.add_argument("pdf_file_in", help="input anz statement to parse")
    parser.add_argument("csv_file_out", help="output file to store csv")
    args = parser.parse_args()

    print(f"Parsing transactions from: {args.pdf_file_in}")

    # Get year from file name.
    match = re.search(r"(\d{4})\.pdf", args.pdf_file_in)
    if match is None:
        print("did not find year in file name")
        return
    year = match.group(1)

    pdf = pdfplumber.open(args.pdf_file_in)

    transactions = []

    for page in pdf.pages:
        top_crop = 100
        bottom_crop = page.height
        if page.page_number == 1:
            top_crop = 385
        if page.page_number == len(pdf.pages):
            bottom_crop = 500
        rect = (0, top_crop, page.width, bottom_crop)
        transaction_area = page.crop(rect)

        settings = {
            "horizontal_strategy": "text",
            "explicit_vertical_lines": [45, 80, 350, 430, 500, 560],
            "intersection_tolerance": 10,
            "min_words_horizontal": 2,
        }

        # Draw the debug image on the CROPPED area, passing your settings
        im = transaction_area.to_image(resolution=150)
        im.debug_tablefinder(settings)
        im.save("debug_table.png", format="PNG")

        # Also extract the actual table data
        table = transaction_area.extract_table(settings)
        for row in table or []:
            if row[0] is None:
                continue
            match = re.search(r"\d{1,2}\s[a-zA-Z]{3}", row[0])
            if match is None:
                continue
            row[0] = row[0] + " " + year
            transactions.append(row)
            row[2] = (
                (row[2] or "0.0")
                .replace("$", "", 1)
                .replace(",", "", 2)
                .replace("S", "", 2)
                .replace("s", "", 2)
            )
            row[3] = (
                (row[3] or "0.0")
                .replace("$", "", 1)
                .replace(",", "", 2)
                .replace("S", "", 2)
                .replace("s", "", 2)
            )
            row[4] = (
                (row[4] or "0.0")
                .replace("$", "", 1)
                .replace(",", "", 2)
                .replace("S", "", 2)
                .replace("s", "", 2)
            )
            row.append(str(float(row[2]) - float(row[3])))

            row[0] = dateparser.parse(row[0]).strftime("%d/%m/%Y")

    # %%
    df = pd.DataFrame(transactions)
    df.columns = [
        "Entered Date",
        "Transaction Description",
        "Credit",
        "Debit",
        "Balance",
        "Amount",
    ]
    df.add
    df = df.drop(columns=["Credit", "Debit"])
    df["Effective Date"] = df["Entered Date"]
    df.to_csv(
        args.csv_file_out,
        columns=[
            "Effective Date",
            "Entered Date",
            "Transaction Description",
            "Amount",
            "Balance",
        ],
        index=False,
    )


if __name__ == "__main__":
    main()
