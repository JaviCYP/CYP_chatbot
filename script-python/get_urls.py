import os
import uuid
import requests
from lxml import etree
import trafilatura
import openai
from pinecone import Pinecone
from dotenv import load_dotenv

load_dotenv()

# CONFIG
SITEMAP_URL = "https://cypcore.com/sitemap_index.xml"
PINECONE_API_KEY = os.getenv("PINECONE_API_KEY")
OPENAI_API_KEY = os.getenv("OPENAI_API_KEY")
INDEX_NAME = "demo-chatbot"
NAMESPACE = "web-cyp"
ERROR_LOG_FILE = "errores_scraping.txt"
SUCCESS_LOG_FILE = "urls_procesadas.txt"

# CLIENTS
pc = Pinecone(api_key=os.getenv("PINECONE_API_KEY"))
index = pc.Index(INDEX_NAME)
client = openai.OpenAI(api_key=os.getenv("OPENAI_API_KEY"))

# UTILS

def get_all_urls_from_sitemap_index(index_url):
    urls = []
    index_resp = requests.get(index_url)
    try:
        index_tree = etree.fromstring(index_resp.content)
    except Exception as e:
        print(f"❌ Error parseando sitemap index: {e}")
        return []

    ns = {"ns": "http://www.sitemaps.org/schemas/sitemap/0.9"}
    sub_sitemaps = [elem.text for elem in index_tree.xpath('//ns:sitemap/ns:loc', namespaces=ns)]
    print(f"Encontrados {len(sub_sitemaps)} sub-sitemaps")

    for sitemap_url in sub_sitemaps:
        try:
            resp = requests.get(sitemap_url)
            tree = etree.fromstring(resp.content)
            urls += [elem.text for elem in tree.xpath('//ns:url/ns:loc', namespaces=ns)]
        except Exception as e:
            print(f"⚠️ Error leyendo sub-sitemap {sitemap_url}: {e}")

    return urls

def get_clean_text(url):
    html = requests.get(url).text
    return trafilatura.extract(html)

def chunk_text(text, chunk_size=500, overlap=100):
    chunks = []
    start = 0
    while start < len(text):
        end = start + chunk_size
        chunks.append(text[start:end])
        start += chunk_size - overlap
    return chunks

def get_embedding(text):
    result = client.embeddings.create(
    model="text-embedding-3-small",
    input=[text]
    )
    return result.data[0].embedding

# Cargar URLs ya procesadas
processed_urls = set()
if os.path.exists(SUCCESS_LOG_FILE):
    with open(SUCCESS_LOG_FILE, "r", encoding="utf-8") as f:
        processed_urls = set(line.strip() for line in f.readlines())

# MAIN
urls = get_all_urls_from_sitemap_index(SITEMAP_URL)
print(f"🔗 {len(urls)} URLs encontradas")

failed_urls = []

for url in urls:
    if url in processed_urls:
        print(f"⏩ {url} ya procesada, se omite.")
        continue

    print(f"🌐 Procesando {url}...")
    try:
        content = get_clean_text(url)
        if not content or len(content) < 300:
            print("⚠️ Contenido vacío o demasiado corto, omitido.")
            continue

        chunks = chunk_text(content)
        vectors = []

        for i, chunk in enumerate(chunks):
            embedding = get_embedding(chunk)
            vectors.append({
                "id": str(uuid.uuid4()),
                "values": embedding,
                "metadata": {
                    "text": chunk,
                    "source": url
                }
            })

        index.upsert(vectors=vectors, namespace=NAMESPACE)
        print(f"✅ Subidos {len(vectors)} chunks de {url}")

        # Guardar éxito
        with open(SUCCESS_LOG_FILE, "a", encoding="utf-8") as f:
            f.write(url + "\n")

    except Exception as e:
        print(f"❌ Error procesando {url}: {e}")
        failed_urls.append(f"{url} - {str(e)}")

# Guardar errores
if failed_urls:
    with open(ERROR_LOG_FILE, "w", encoding="utf-8") as f:
        for line in failed_urls:
            f.write(line + "\n")
    print(f"⚠️ {len(failed_urls)} errores guardados en {ERROR_LOG_FILE}")

print("🎉 Proceso completado.")
