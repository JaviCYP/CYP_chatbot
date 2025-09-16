import itertools
import docx
import streamlit as st
from pypdf import PdfReader
import uuid
import openai
from pinecone import Pinecone
import hashlib
from datetime import datetime
from pptx import Presentation
import pandas as pd
import os
import openpyxl
from azure.storage.blob import BlobServiceClient, BlobClient, ContainerClient
from dotenv import load_dotenv
import json

load_dotenv()

# Config
AZURE_CONN_STRING = os.getenv("AZURE_STORAGE_CONNECTION_STRING")
NEW_CONTAINER = "new-documents"
OLD_CONTAINER = "old-documents"
TEMP_DIR = "temp"
NAMESPACE = "web-cyp"
INDEX_NAME = "demo-chatbot"
use_embedded_model = True
PINECONE_API_KEY = os.getenv("PINECONE_API_KEY")
OPENAI_API_KEY = os.getenv("OPENAI_API_KEY")


if not PINECONE_API_KEY or not OPENAI_API_KEY:
    print("Las variables de entorno PINECONE_API_KEY y OPENAI_API_KEY deben estar definidas.")
    exit(1)

# Inicializar Azure y Pinecone
blob_service = BlobServiceClient.from_connection_string(AZURE_CONN_STRING)
pc = Pinecone(api_key=os.getenv("PINECONE_API_KEY"))
index = pc.Index(INDEX_NAME)
client = openai.OpenAI(api_key=os.getenv("OPENAI_API_KEY"))

os.makedirs(TEMP_DIR, exist_ok=True)

def extract_text_from_file(file_path):
    ext = os.path.splitext(file_path)[1].lower()

    try:
        if ext == '.pdf':
            return extract_text_from_pdf(file_path)
        elif ext == '.docx':
            return extract_text_from_docx(file_path)
        elif ext == '.pptx':
            return extract_text_from_pptx(file_path)
        elif ext in ['.xlsx', '.xls', '.csv']:
            return extract_text_from_excel(file_path, 'csv' if ext == '.csv' else 'excel')
        elif ext == '.txt':
            with open(file_path, 'r', encoding='utf-8') as f:
                return f.read()
        elif ext == '.json':
            return extract_text_from_json_video_file(file_path)
        else:
            print(f"❌ Formato de archivo no soportado: {ext}")
            return None
    except Exception as e:
        print(f"❌ Error extrayendo texto de {file_path}: {e}")
        return None



def extract_text_from_pdf(file_path):
    with open(file_path, 'rb') as f:
        reader = PdfReader(f)
        text = ""
        for page in reader.pages:
            content = page.extract_text()
            if content:
                text += content
        return text

def extract_text_from_docx(file_path):
    doc = docx.Document(file_path)
    return "\n".join([para.text for para in doc.paragraphs])

def extract_text_from_json_video_file(file_path):
    try:
        with open(file_path, 'r', encoding='utf-8') as f:
            data = json.load(f)
        
        textos = []
        for video in data:
            titulo = video.get("titulo", "")
            descripcion = video.get("descripcion", "")
            url = video.get("url", "")
            full_text = f"{titulo}\n{descripcion}\n{url}"
            textos.append(full_text)
        
        return "\n\n".join(textos)
    except Exception as e:
        print(f"❌ Error leyendo JSON de vídeos: {e}")
        return None


def extract_text_from_pptx(file_path):
    prs = Presentation(file_path)
    text = []
    for slide in prs.slides:
        for shape in slide.shapes:
            if hasattr(shape, "text"):
                text.append(shape.text)
    return "\n".join(text)

def extract_text_from_excel(file_path, file_type):
    try:
        if file_type == 'csv':
            df = pd.read_csv(file_path)
        else:
            df = pd.read_excel(file_path, engine='openpyxl')
        
        text = ""
        for col in df.columns:
            text += f"COLUMNA {col}:\n"
            text += df[col].dropna().astype(str).str.cat(sep='\n')
            text += "\n\n"
        return text.strip()
    except Exception as e:
        print(f"❌ Error leyendo Excel: {e}")
        return ""


# Resto del código sigue igual...
def chunk_text(text, chunk_size=500, overlap=100):
    chunks = []
    start = 0
    while start < len(text):
        end = start + chunk_size
        chunks.append(text[start:end])
        start += chunk_size - overlap
    return chunks

def get_embedding(text):
    response = client.embeddings.create( 
        input=[text],
        model="text-embedding-3-small"
    )
    return response.data[0].embedding

def move_blob_to_old(blob_name):
    src_blob = blob_service.get_blob_client(NEW_CONTAINER, blob_name)
    dst_blob = blob_service.get_blob_client(OLD_CONTAINER, blob_name)
    dst_blob.start_copy_from_url(src_blob.url)
    src_blob.delete_blob()
    print(f"✅ {blob_name} movido a {OLD_CONTAINER}")

def process_files():
    container = blob_service.get_container_client(NEW_CONTAINER)
    blobs = container.list_blobs()

    for blob in blobs:
        blob_name = blob.name
        print(f"📥 Descargando {blob_name}...")

        # Descargar archivo temporalmente
        local_path = os.path.join(TEMP_DIR, os.path.basename(blob_name))
        with open(local_path, "wb") as f:
            download_stream = blob_service.get_blob_client(NEW_CONTAINER, blob_name).download_blob()
            f.write(download_stream.readall())

        # Procesar
        try:
            text = extract_text_from_file(local_path)
            if not text:
                print(f"⚠️  Sin texto extraído de {blob_name}, se omite.")
                continue

            chunks = chunk_text(text)
            vectors = []
            for i, chunk in enumerate(chunks):
                embedding = get_embedding(chunk)
                vectors.append({
                    "id": f"{blob_name}_{i}",
                    "values": embedding,
                    "metadata": {
                        "text": chunk,
                        "source": blob_name,
                        "processed_at": datetime.now().isoformat()
                    }
                })

            for i in range(0, len(vectors), 100):
                index.upsert(vectors=vectors[i:i+100], namespace=NAMESPACE)

            move_blob_to_old(blob_name)

        except Exception as e:
            print(f"❌ Error procesando {blob_name}: {e}")

        finally:
            if os.path.exists(local_path):
                os.remove(local_path)

    print("✅ Todos los archivos procesados.")

if __name__ == "__main__":
    process_files()






# Interfaz STREAMLIT

# # Interfaz de usuario actualizada
# st.title("📄 Cargador de documentos a Pinecone")

# # Cambiamos el file_uploader para aceptar múltiples formatos
# uploaded_file = st.file_uploader("Sube tu documento", 
#                                 type=["pdf", "docx", "pptx", "xlsx", "csv", "txt"])

# if uploaded_file:
#     with st.spinner(f"Extrayendo texto del {uploaded_file.name}..."):
#         text = extract_text_from_file(uploaded_file)
#         if text:
#             st.success(f"✅ Texto extraído de {uploaded_file.name}")
#             st.text_area("Vista previa del texto", text[:1000], height=300)

#     chunks = chunk_text(text)
#     st.info(f"📚 Fragmentos generados: {len(chunks)}")

#     if st.button("📤 Enviar a Pinecone"):
#         with st.spinner("Subiendo..."):
#             vectors = []
#             for chunk in chunks:
#                 embedding = get_embedding(chunk)
#                 vectors.append({
#                     "id": str(uuid.uuid4()),
#                     "values": embedding,
#                     "metadata": {
#                         "text": chunk,
#                         "source": uploaded_file.name,
#                         "file_type": uploaded_file.name.split('.')[-1]
#                     }
#                 })
            
#             batch_size = 100
#             for i in range(0, len(vectors), batch_size):
#                 batch = vectors[i:i + batch_size]
#                 index.upsert(vectors=batch, namespace=NAMESPACE)
#                 st.write(f"Subidos {min(i + batch_size, len(vectors))}/{len(vectors)} vectores")
        
#         st.success("✅ Fragmentos subidos correctamente.")

#         st.markdown("---")

# st.header("🧠 Pregunta al chatbot sobre tus documentos")

# user_question = st.text_input("Escribe tu pregunta:")

# if st.button("❓ Consultar"):
#     if not user_question.strip():
#         st.warning("Por favor, escribe una pregunta.")
#     else:
#         with st.spinner("Buscando respuesta..."):
#             question_embed = get_embedding(user_question)

#             results = index.query(
#                 vector=question_embed,
#                 namespace=NAMESPACE,
#                 top_k=5,
#                 include_metadata=True
#             )

#             context = ""
#             for match in results["matches"]:
#                 context += match["metadata"]["text"] + "\n\n"

#             prompt = f"""Eres un asistente útil. Responde a la siguiente pregunta basándote en el contexto de los documentos:

#             CONTEXTO:
#             {context}

#             PREGUNTA:
#             {user_question}

#             RESPUESTA:"""
            
#             response = client.chat.completions.create(
#                 model="gpt-4o",
#                 messages=[
#                     {"role": "system", "content": "Eres un experto en interpretar documentos."},
#                     {"role": "user", "content": prompt}
#                 ],
#                 temperature=0.3,
#                 max_tokens=500
#             )

#             st.success("✅ Respuesta generada:")
#             st.write(response.choices[0].message.content)