from transformers import BertTokenizer, BertForSequenceClassification
import torch
import sys
import json
import time
import os

# === Загружаем модель ===
model_path = "stream_classifier_model"
tokenizer = BertTokenizer.from_pretrained(model_path)
model = BertForSequenceClassification.from_pretrained(model_path)
device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
model.to(device)
model.eval()

# === Путь к файлу для сохранения предсказаний ===
os.makedirs("data", exist_ok=True)
PREDICTIONS_FILE = "data/predictions.jsonl"

# === Функция предсказания ===
def predict(text: str) -> int:
    inputs = tokenizer(
        text.lower(),
        return_tensors="pt",
        truncation=True,
        padding=True,
        max_length=128
    )
    inputs = {k: v.to(device) for k, v in inputs.items()}

    with torch.no_grad():
        outputs = model(**inputs)
        pred = torch.argmax(outputs.logits, dim=1).item()
    return pred

# === Главный цикл ===
if __name__ == "__main__":
    while True:
        line = sys.stdin.readline()

        if not line:
            time.sleep(0.05)
            continue

        try:
            data = json.loads(line.strip())
            text = data.get("text", "")
            if not text:
                continue

            label = predict(text)
            result = {"text": text, "label": label}

            with open(PREDICTIONS_FILE, "a", encoding="utf-8") as f:
                f.write(json.dumps(result, ensure_ascii=False) + "\n")

            print(json.dumps(result, ensure_ascii=False))
            sys.stdout.flush()

        except Exception as e:
            print(json.dumps({"error": str(e)}, ensure_ascii=False), file=sys.stderr)
            sys.stderr.flush()
            time.sleep(0.1)