import grpc
from concurrent import futures
import gzip
import pandas as pd
import numpy as np
import classification_pb2 as classification_pb2
import classification_pb2_grpc
import time

class ClassificationServicer(classification_pb2_grpc.ClassificationServicer):
    def __init__(self):
        self.k = 5
        self.class_index_to_name = {
            1: 'World',
            2: 'Sports',
            3: 'Business', 
            4: 'Sci/Tech'
        }
        print("Loading training data...")
        self.training_set = pd.read_csv('data/train.csv')
        print("Training data loaded successfully")
    
    def ClassifyText(self, request, context):
        start_time = time.time()
        
        try:
            text_to_classify = request.text
            print(" request.text: ", request)
            print(f"Processing request {request.request_id}: {text_to_classify[:30]}...")
            
            # Calculate distances to all training examples
            distances = []
            for (index, row) in self.training_set.iterrows():
                training_text = row['Description']
                ncd = self.calculate_ncd(text_to_classify, training_text)
                distances.append(ncd)
            
            # Get k nearest neighbors
            sorted_idx = np.argsort(np.array(distances))
            top_k_class = self.training_set.iloc[sorted_idx[:self.k]]
            predict_class = top_k_class['Class Index'].mode().iloc[0]
            
            processing_time = f"{time.time() - start_time:.2f}s"
            
            return classification_pb2.ClassificationResponse(
                original_text=text_to_classify,
                classified_topic=self.class_index_to_name[predict_class],
                class_index=int(predict_class),
                processing_time=processing_time,
                neighbors_checked=len(distances)
            )
            
        except Exception as e:
            return classification_pb2.ClassificationResponse(
                error=f"Classification failed: {str(e)}"
            )
    
    def HealthCheck(self, request, context):
        return classification_pb2.HealthResponse(status="healthy")
    
    def calculate_ncd(self, x1, x2):
        Cx1 = len(gzip.compress(x1.encode()))
        Cx2 = len(gzip.compress(x2.encode()))
        x1x2 = " ".join([x1, x2])
        Cx1x2 = len(gzip.compress(x1x2.encode()))
        return (Cx1x2 - min(Cx1, Cx2)) / max(Cx1, Cx2)

def serve():
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))
    classification_pb2_grpc.add_ClassificationServicer_to_server(
        ClassificationServicer(), server)
    server.add_insecure_port('[::]:50051')
    server.start()
    print("gRPC Server running on port 50051...")
    server.wait_for_termination()

if __name__ == '__main__':
    serve()