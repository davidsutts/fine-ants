# %% imports
import argparse
import re
from datetime import datetime
from sre_parse import parse

import dateparser
import pandas as pd
import pdfplumber


def main():
    parser = argparse.ArgumentParser("anz_to_csv")
    parser.add_argument("pdf_file_in", help="input anz statement to parse")
    parser.add_argument("csv_file_out", help="output file to store csv")
    args = parser.parse_args()

    print(f"Parsing transactions from: {args.pdf_file_in}")

    pdf = pdfplumber.open(args.pdf_file_in)

    transactions = []

    for page in pdf.pages:
        if page.page_number == 2:
            continue
        top_crop = 100
        bottom_crop = page.height
        if page.page_number == 1:
            top_crop = 485
        if page.page_number == len(pdf.pages):
            bottom_crop = 400
        rect = (0, top_crop, page.width, bottom_crop)
        transaction_area = page.crop(rect)

        settings = {
            "vertical_strategy": "explicit",
            "horizontal_strategy": "text",
            "explicit_vertical_lines": [70, 110, 180, 350, 415, 470, 525],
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
            if row[2] == "OPENING BALANCE":
                continue
            if row[2] == "CURRENT BALANCE":
                break
            parsed_date = dateparser.parse(row[0])
            if parsed_date is None:
                continue
            transactions.append(row)
            row[3] = (
                (row[3] or "0.0")
                .replace("$", "", 1)
                .replace(",", "", 1)
            )
            row[4] = (
                (row[4] or "0.0")
                .replace("$", "", 1)
                .replace(",", "", 1)
            )
            row[5] = (
                (row[5] or "0.0")
                .replace("$", "", 1)
                .replace(",", "", 1)
            )
            debit = 0.0
            credit = 0.0
            try :
                debit = float(row[3])
            except:
                continue
            try :
                credit = float(row[4])
            except:
                continue
            if credit is None:
                continue
            row.append(str(credit - debit))

            row[0] = parsed_date.strftime("%d/%m/%Y")
            print(row)

    # %%
    df = pd.DataFrame(transactions)
    df.columns = [
        "Entered Date",
        "Effective Date",
        "Transaction Description",
        "Debit",
        "Credit",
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
