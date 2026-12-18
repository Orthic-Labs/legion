import os


def load(path):
    with open(path) as handle:
        return handle.read()


def main():
    print(load(os.environ["APP_CONFIG"]))
